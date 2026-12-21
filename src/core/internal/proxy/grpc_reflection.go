package proxy

// 纯 Go gRPC Server Reflection 客户端（支持 v1 与 v1alpha 自动回退）与持久化缓存辅助。
// 零新增第三方依赖：直接使用 protowire 编解码 ServerReflectionRequest / ServerReflectionResponse。

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"qing/core/internal/atomicfile"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

const (
	reflectionPathV1      = "/grpc.reflection.v1.ServerReflection/ServerReflectionInfo"
	reflectionPathV1Alpha = "/grpc.reflection.v1alpha.ServerReflection/ServerReflectionInfo"
	maxReflServices       = 200
	maxReflFiles          = 500
	maxReflFrameBytes     = 16 * 1024 * 1024
	maxReflTotalBytes     = 64 * 1024 * 1024
)

func readReflBounded(r io.Reader, n uint32) ([]byte, error) {
	if n == 0 {
		return nil, nil
	}
	initCap := int(n)
	if initCap > 32*1024 {
		initCap = 32 * 1024
	}
	buf := make([]byte, 0, initCap)
	var chunk [32 * 1024]byte
	rem := int64(n)
	for rem > 0 {
		want := len(chunk)
		if int64(want) > rem {
			want = int(rem)
		}
		nr, err := r.Read(chunk[:want])
		if nr > 0 {
			buf = append(buf, chunk[:nr]...)
			rem -= int64(nr)
		}
		if err != nil {
			if err == io.EOF && rem == 0 {
				return buf, nil
			}
			if err == io.EOF {
				return buf, io.ErrUnexpectedEOF
			}
			return buf, err
		}
	}
	return buf, nil
}

// ReflectionCacheEntry 保存单个目标地址拉取到的 Reflection 描述符缓存。
type ReflectionCacheEntry struct {
	Target    string   `json:"target"`
	Protocol  string   `json:"protocol"` // grpc | grpc-h2c
	FetchedAt int64    `json:"fetchedAt"`
	Version   string   `json:"version,omitempty"` // v1 | v1alpha
	Services  []string `json:"services"`
	FilesB64  []string `json:"filesB64"`
}

// ReflectionCacheSummary 是返回给 UI 的不含大块描述符字节的摘要。
type ReflectionCacheSummary struct {
	Target    string   `json:"target"`
	Protocol  string   `json:"protocol"`
	FetchedAt int64    `json:"fetchedAt"`
	Version   string   `json:"version,omitempty"`
	Services  []string `json:"services"`
	FileCount int      `json:"fileCount"`
}

// Summary 返回不含 FilesB64 的轻量摘要。
func (e ReflectionCacheEntry) Summary() ReflectionCacheSummary {
	return ReflectionCacheSummary{
		Target:    e.Target,
		Protocol:  e.Protocol,
		FetchedAt: e.FetchedAt,
		Version:   e.Version,
		Services:  append([]string{}, e.Services...),
		FileCount: len(e.FilesB64),
	}
}

// DecodeFiles 将缓存条目里的 Base64 FileDescriptorProto 解回结构体切片。
func (e ReflectionCacheEntry) DecodeFiles() []*descriptorpb.FileDescriptorProto {
	out := make([]*descriptorpb.FileDescriptorProto, 0, len(e.FilesB64))
	for _, b64 := range e.FilesB64 {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			continue
		}
		fdp := &descriptorpb.FileDescriptorProto{}
		if err := proto.Unmarshal(raw, fdp); err != nil {
			continue
		}
		out = append(out, fdp)
	}
	return out
}

// LoadReflectionCache 从 JSON 文件读取反射缓存。
func LoadReflectionCache(path string) (map[string]ReflectionCacheEntry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]ReflectionCacheEntry{}, nil
		}
		return nil, err
	}
	var m map[string]ReflectionCacheEntry
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]ReflectionCacheEntry{}
	}
	return m, nil
}

// SaveReflectionCache 原子持久化反射缓存。
func SaveReflectionCache(path string, cache map[string]ReflectionCacheEntry) error {
	if cache == nil {
		cache = map[string]ReflectionCacheEntry{}
	}
	b, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(path, b, 0o600)
}

// ReflectionCacheToDescriptors 将整份缓存转换为 ProtoRegistry.SetReflectionFiles 所需格式。
func ReflectionCacheToDescriptors(cache map[string]ReflectionCacheEntry) map[string][]*descriptorpb.FileDescriptorProto {
	out := make(map[string][]*descriptorpb.FileDescriptorProto, len(cache))
	for k, entry := range cache {
		fds := entry.DecodeFiles()
		if len(fds) > 0 {
			out[k] = fds
		}
	}
	return out
}

// ReflectionRequest 封装一次 Server Reflection 拉取参数。
type ReflectionRequest struct {
	Target   string
	Protocol string // "grpc" (TLS h2) | "grpc-h2c" (h2c)
	Metadata [][2]string
	Timeout  time.Duration
}

// FetchReflection 从目标 gRPC 服务拉取全部服务与递归依赖的 FileDescriptorProto。
// 优先尝试 v1，若返回 UNIMPLEMENTED (12) 或 HTTP 404/415 则自动回退 v1alpha。
func FetchReflection(ctx context.Context, client *http.Client, req ReflectionRequest) (*ReflectionCacheEntry, error) {
	target := strings.TrimSpace(req.Target)
	low := strings.ToLower(target)
	if strings.HasPrefix(low, "https://") {
		target = target[len("https://"):]
	} else if strings.HasPrefix(low, "http://") {
		target = target[len("http://"):]
	}
	target = strings.TrimRight(target, "/")
	if target == "" {
		return nil, fmt.Errorf("reflection target is empty")
	}
	protoMode := strings.ToLower(strings.TrimSpace(req.Protocol))
	if protoMode == "" {
		protoMode = "grpc"
	}
	scheme := "https"
	if protoMode == "grpc-h2c" || protoMode == "h2c" {
		scheme = "http"
		protoMode = "grpc-h2c"
	} else {
		protoMode = "grpc"
	}
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}

	entry, ver, err := fetchReflectionWithPath(ctx, client, scheme, target, protoMode, req.Metadata, reflectionPathV1, "v1")
	if err == nil {
		entry.Version = ver
		return entry, nil
	}
	// 仅在 v1 未实现或路径不支持时回退 v1alpha
	if !shouldFallbackReflectionV1Alpha(err) {
		return nil, err
	}
	entry2, ver2, err2 := fetchReflectionWithPath(ctx, client, scheme, target, protoMode, req.Metadata, reflectionPathV1Alpha, "v1alpha")
	if err2 != nil {
		return nil, fmt.Errorf("v1: %v; v1alpha: %v", err, err2)
	}
	entry2.Version = ver2
	return entry2, nil
}

type reflectionHTTPError struct {
	httpStatus int
	grpcStatus string
	msg        string
}

func (e *reflectionHTTPError) Error() string {
	if e.grpcStatus != "" {
		name := GRPCStatusName(e.grpcStatus)
		if name != "" {
			return fmt.Sprintf("grpc-status %s (%s): %s", e.grpcStatus, name, e.msg)
		}
		return fmt.Sprintf("grpc-status %s: %s", e.grpcStatus, e.msg)
	}
	return fmt.Sprintf("http %d: %s", e.httpStatus, e.msg)
}

func shouldFallbackReflectionV1Alpha(err error) bool {
	re, ok := err.(*reflectionHTTPError)
	if !ok {
		return false
	}
	return re.grpcStatus == "12" || re.httpStatus == http.StatusNotFound || re.httpStatus == http.StatusUnsupportedMediaType
}

func fetchReflectionWithPath(
	ctx context.Context,
	client *http.Client,
	scheme, target, protoMode string,
	metadata [][2]string,
	methodPath, version string,
) (*ReflectionCacheEntry, string, error) {
	urlStr := scheme + "://" + target + methodPath
	pr, pw := io.Pipe()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, urlStr, pr)
	if err != nil {
		_ = pw.Close()
		return nil, version, err
	}
	httpReq.Header.Set("Content-Type", "application/grpc")
	httpReq.Header.Set("Te", "trailers")
	httpReq.Header.Set("User-Agent", "qing-grpc-reflection/1.0")
	for _, kv := range metadata {
		k := strings.TrimSpace(kv[0])
		if k != "" && !strings.HasPrefix(k, ":") {
			httpReq.Header.Add(k, kv[1])
		}
	}

	writeFrame := func(msg []byte) error {
		var hdr [5]byte
		hdr[0] = 0
		binary.BigEndian.PutUint32(hdr[1:5], uint32(len(msg)))
		if _, err := pw.Write(hdr[:]); err != nil {
			return err
		}
		_, err := pw.Write(msg)
		return err
	}

	// 启动双向流：先发 list_services
	errCh := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				errCh <- fmt.Errorf("reflection panic: %v", r)
			}
		}()
		errCh <- writeFrame(encodeReflListServices())
	}()

	resp, err := client.Do(httpReq)
	if err != nil {
		_ = pw.Close()
		return nil, version, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_ = pw.Close()
		st, msg := ExtractGRPCStatus(headersToSlice(resp.Trailer), headersToSlice(resp.Header))
		return nil, version, &reflectionHTTPError{httpStatus: resp.StatusCode, grpcStatus: st, msg: msg}
	}

	// 若 HTTP 200 但 header 直接带非 0 grpc-status（trailers-only 响应）
	if st, msg := ExtractGRPCStatus(nil, headersToSlice(resp.Header)); st != "" && st != "0" {
		_ = pw.Close()
		return nil, version, &reflectionHTTPError{httpStatus: resp.StatusCode, grpcStatus: st, msg: msg}
	}

	var totalReflBytes int64
	readNextFrame := func() ([]byte, error) {
		var hdr [5]byte
		if _, err := io.ReadFull(resp.Body, hdr[:]); err != nil {
			return nil, err
		}
		flag := hdr[0]
		ln := binary.BigEndian.Uint32(hdr[1:5])
		if ln > maxReflFrameBytes {
			return nil, fmt.Errorf("reflection frame too large: %d", ln)
		}
		payload, rerr := readReflBounded(resp.Body, ln)
		if rerr != nil {
			return nil, rerr
		}
		if flag&0x01 != 0 {
			enc := strings.TrimSpace(resp.Header.Get("Grpc-Encoding"))
			if enc == "" {
				enc = "gzip"
			}
			remain := int64(maxReflTotalBytes) - totalReflBytes
			if remain <= 0 {
				return nil, fmt.Errorf("reflection total size limit (%d bytes) exceeded", maxReflTotalBytes)
			}
			capBytes := int64(maxReflFrameBytes)
			if remain < capBytes {
				capBytes = remain
			}
			dec, derr := DecodeBodyBytes(payload, enc, capBytes)
			if derr != nil {
				return nil, derr
			}
			totalReflBytes += int64(len(dec))
			return dec, nil
		}
		totalReflBytes += int64(len(payload))
		if totalReflBytes > maxReflTotalBytes {
			return nil, fmt.Errorf("reflection total size limit (%d bytes) exceeded", maxReflTotalBytes)
		}
		return payload, nil
	}

	// 等待首帧发送结果
	if werr := <-errCh; werr != nil {
		_ = pw.Close()
		return nil, version, werr
	}

	// 1. 读取 list_services 响应
	firstFrame, err := readNextFrame()
	if err != nil {
		_ = pw.Close()
		st, msg := ExtractGRPCStatus(headersToSlice(resp.Trailer), headersToSlice(resp.Header))
		if st != "" && st != "0" {
			return nil, version, &reflectionHTTPError{httpStatus: resp.StatusCode, grpcStatus: st, msg: msg}
		}
		return nil, version, err
	}
	rResp, err := parseReflectionResponse(firstFrame)
	if err != nil {
		_ = pw.Close()
		return nil, version, err
	}
	if rResp.errCode != 0 {
		_ = pw.Close()
		return nil, version, &reflectionHTTPError{httpStatus: 200, grpcStatus: fmt.Sprintf("%d", rResp.errCode), msg: rResp.errMsg}
	}

	var services []string
	for _, svc := range rResp.services {
		if strings.HasPrefix(svc, "grpc.reflection.") {
			continue
		}
		services = append(services, svc)
		if len(services) >= maxReflServices {
			break
		}
	}

	// 2. 按服务符号拉取 FileDescriptorProto，并递归补齐依赖（带文件数上限防资源耗尽）
	filesByName := make(map[string]*descriptorpb.FileDescriptorProto)
	fileOrder := make([]string, 0)
	pendingDeps := make([]string, 0)
	requestedDeps := make(map[string]bool)

	recordRawFDs := func(rawList [][]byte) {
		for _, raw := range rawList {
			if len(filesByName) >= maxReflFiles {
				break
			}
			fdp := &descriptorpb.FileDescriptorProto{}
			if uerr := proto.Unmarshal(raw, fdp); uerr != nil {
				continue
			}
			name := fdp.GetName()
			if name == "" {
				continue
			}
			if _, exists := filesByName[name]; !exists {
				filesByName[name] = fdp
				fileOrder = append(fileOrder, name)
				for _, dep := range fdp.GetDependency() {
					if len(requestedDeps) >= maxReflFiles*2 {
						break
					}
					if !requestedDeps[dep] && filesByName[dep] == nil {
						requestedDeps[dep] = true
						pendingDeps = append(pendingDeps, dep)
					}
				}
			}
		}
	}

	for _, svc := range services {
		if len(filesByName) >= maxReflFiles {
			break
		}
		if err := writeFrame(encodeReflFileContainingSymbol(svc)); err != nil {
			_ = pw.Close()
			return nil, version, err
		}
		fr, err := readNextFrame()
		if err != nil {
			break
		}
		sr, err := parseReflectionResponse(fr)
		if err != nil || sr.errCode != 0 {
			continue
		}
		recordRawFDs(sr.fileDescProtos)
	}

	for len(pendingDeps) > 0 && len(filesByName) < maxReflFiles {
		dep := pendingDeps[0]
		pendingDeps = pendingDeps[1:]
		if filesByName[dep] != nil {
			continue
		}
		if err := writeFrame(encodeReflFileByFilename(dep)); err != nil {
			break
		}
		fr, err := readNextFrame()
		if err != nil {
			break
		}
		sr, err := parseReflectionResponse(fr)
		if err != nil || sr.errCode != 0 {
			continue
		}
		recordRawFDs(sr.fileDescProtos)
	}

	_ = pw.Close()
	// 限制收尾 drain 字节数，防止服务端未关流时拖拽至超时
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if st, msg := ExtractGRPCStatus(headersToSlice(resp.Trailer), headersToSlice(resp.Header)); st != "" && st != "0" {
		if len(filesByName) == 0 {
			return nil, version, &reflectionHTTPError{httpStatus: resp.StatusCode, grpcStatus: st, msg: msg}
		}
	}

	filesB64 := make([]string, 0, len(fileOrder))
	for _, name := range fileOrder {
		fdp := filesByName[name]
		if fdp == nil {
			continue
		}
		raw, merr := proto.Marshal(fdp)
		if merr != nil {
			continue
		}
		filesB64 = append(filesB64, base64.StdEncoding.EncodeToString(raw))
	}

	return &ReflectionCacheEntry{
		Target:    target,
		Protocol:  protoMode,
		FetchedAt: time.Now().UnixMilli(),
		Version:   version,
		Services:  services,
		FilesB64:  filesB64,
	}, version, nil
}

// ---------- ServerReflectionRequest / Response wire helpers ----------

func encodeReflListServices() []byte {
	// field 7: string list_services = "*"
	var b []byte
	b = protowire.AppendTag(b, 7, protowire.BytesType)
	b = protowire.AppendString(b, "*")
	return b
}

func encodeReflFileContainingSymbol(sym string) []byte {
	// field 4: string file_containing_symbol
	var b []byte
	b = protowire.AppendTag(b, 4, protowire.BytesType)
	b = protowire.AppendString(b, sym)
	return b
}

func encodeReflFileByFilename(name string) []byte {
	// field 3: string file_by_filename
	var b []byte
	b = protowire.AppendTag(b, 3, protowire.BytesType)
	b = protowire.AppendString(b, name)
	return b
}

type parsedReflResponse struct {
	fileDescProtos [][]byte
	services       []string
	errCode        int32
	errMsg         string
}

func parseReflectionResponse(b []byte) (parsedReflResponse, error) {
	var out parsedReflResponse
	rem := b
	for len(rem) > 0 {
		num, typ, n := protowire.ConsumeTag(rem)
		if n < 0 {
			return out, protowire.ParseError(n)
		}
		rem = rem[n:]
		switch {
		case num == 4 && typ == protowire.BytesType:
			sub, m := protowire.ConsumeBytes(rem)
			if m < 0 {
				return out, protowire.ParseError(m)
			}
			rem = rem[m:]
			// FileDescriptorResponse: repeated bytes file_descriptor_proto = 1
			srem := sub
			for len(srem) > 0 {
				sn, st, snLen := protowire.ConsumeTag(srem)
				if snLen < 0 {
					return out, protowire.ParseError(snLen)
				}
				srem = srem[snLen:]
				if sn == 1 && st == protowire.BytesType {
					fd, fm := protowire.ConsumeBytes(srem)
					if fm < 0 {
						return out, protowire.ParseError(fm)
					}
					srem = srem[fm:]
					cp := make([]byte, len(fd))
					copy(cp, fd)
					out.fileDescProtos = append(out.fileDescProtos, cp)
				} else {
					sk := protowire.ConsumeFieldValue(sn, st, srem)
					if sk < 0 {
						return out, protowire.ParseError(sk)
					}
					srem = srem[sk:]
				}
			}
		case num == 6 && typ == protowire.BytesType:
			sub, m := protowire.ConsumeBytes(rem)
			if m < 0 {
				return out, protowire.ParseError(m)
			}
			rem = rem[m:]
			// ListServiceResponse: repeated ServiceResponse service = 1; ServiceResponse.name = 1
			srem := sub
			for len(srem) > 0 {
				sn, st, snLen := protowire.ConsumeTag(srem)
				if snLen < 0 {
					return out, protowire.ParseError(snLen)
				}
				srem = srem[snLen:]
				if sn == 1 && st == protowire.BytesType {
					svcMsg, sm := protowire.ConsumeBytes(srem)
					if sm < 0 {
						return out, protowire.ParseError(sm)
					}
					srem = srem[sm:]
					mrem := svcMsg
					for len(mrem) > 0 {
						mn, mt, mnLen := protowire.ConsumeTag(mrem)
						if mnLen < 0 {
							return out, protowire.ParseError(mnLen)
						}
						mrem = mrem[mnLen:]
						if mn == 1 && mt == protowire.BytesType {
							name, nm := protowire.ConsumeString(mrem)
							if nm < 0 {
								return out, protowire.ParseError(nm)
							}
							mrem = mrem[nm:]
							if name != "" {
								out.services = append(out.services, name)
							}
						} else {
							sk := protowire.ConsumeFieldValue(mn, mt, mrem)
							if sk < 0 {
								return out, protowire.ParseError(sk)
							}
							mrem = mrem[sk:]
						}
					}
				} else {
					sk := protowire.ConsumeFieldValue(sn, st, srem)
					if sk < 0 {
						return out, protowire.ParseError(sk)
					}
					srem = srem[sk:]
				}
			}
		case num == 7 && typ == protowire.BytesType:
			sub, m := protowire.ConsumeBytes(rem)
			if m < 0 {
				return out, protowire.ParseError(m)
			}
			rem = rem[m:]
			// ErrorResponse: int32 error_code = 1; string error_message = 2
			srem := sub
			for len(srem) > 0 {
				sn, st, snLen := protowire.ConsumeTag(srem)
				if snLen < 0 {
					return out, protowire.ParseError(snLen)
				}
				srem = srem[snLen:]
				if sn == 1 && st == protowire.VarintType {
					v, vm := protowire.ConsumeVarint(srem)
					if vm < 0 {
						return out, protowire.ParseError(vm)
					}
					srem = srem[vm:]
					out.errCode = int32(v)
				} else if sn == 2 && st == protowire.BytesType {
					v, vm := protowire.ConsumeString(srem)
					if vm < 0 {
						return out, protowire.ParseError(vm)
					}
					srem = srem[vm:]
					out.errMsg = v
				} else {
					sk := protowire.ConsumeFieldValue(sn, st, srem)
					if sk < 0 {
						return out, protowire.ParseError(sk)
					}
					srem = srem[sk:]
				}
			}
		default:
			sk := protowire.ConsumeFieldValue(num, typ, rem)
			if sk < 0 {
				return out, protowire.ParseError(sk)
			}
			rem = rem[sk:]
		}
	}
	return out, nil
}
