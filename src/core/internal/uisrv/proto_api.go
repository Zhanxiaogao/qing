package uisrv

// Phase 3 A4/A5：.proto Schema 配置管理与 gRPC / gRPC-Web / Protobuf 结构化解码 API。
//
// 端点：
// - GET  /api/proto/config  返回 .proto 配置与当前编译状态（已加载文件数、Message/Method 列表、错误）
// - POST /api/proto/config  更新并重新编译 .proto，原子持久化到 proto_schemas.json
// - POST /api/proto/decode  对指定 Flow 的 req/resp 或任意 rawB64 负载执行 gRPC 解帧/解压 + .proto Schema 解码

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"qing/core/internal/atomicfile"
	"qing/core/internal/grpcclient"
	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

func (a *Server) protoSchemaPath() string {
	p := a.configPath
	if p == "" {
		p = chooseConfigPath(a.certMgr)
	}
	dir := filepath.Dir(p)
	if dir == "" || dir == "." {
		dir = "."
	}
	return filepath.Join(dir, "proto_schemas.json")
}

// loadProtoSchemasAndReflectionAsync 启动期合并读取 proto_schemas.json 与反射缓存，
// 在后台 goroutine 中执行单次 Init rebuild，避免阻塞 uisrv.New 启动与双重全量编译。
func (a *Server) loadProtoSchemasAndReflectionAsync() {
	if a.srv == nil {
		return
	}
	var cfg proxy.ProtoSchemaConfig
	hasCfg := false
	if b, err := os.ReadFile(a.protoSchemaPath()); err == nil {
		if err := json.Unmarshal(b, &cfg); err != nil {
			log.Printf("parse proto_schemas.json failed: %v", err)
		} else {
			hasCfg = true
		}
	} else if !os.IsNotExist(err) {
		log.Printf("read proto_schemas.json failed: %v", err)
	}

	cache, rerr := proxy.LoadReflectionCache(a.protoReflectionCachePath())
	if rerr != nil {
		log.Printf("load proto_reflection_cache.json failed: %v", rerr)
		cache = nil
	}
	if len(cache) > 0 {
		a.protoReflMu.Lock()
		a.protoReflCache = cache
		a.protoReflMu.Unlock()
	}
	if !hasCfg && len(cache) == 0 {
		return
	}
	cacheSnap := cloneReflectionCacheMap(cache)
	go func() {
		descMap := proxy.ReflectionCacheToDescriptors(cacheSnap)
		a.srv.ProtoRegistry().Init(cfg, descMap)
		a.broadcastConfigChanged("proto")
	}()
}

func cloneReflectionCacheMap(in map[string]proxy.ReflectionCacheEntry) map[string]proxy.ReflectionCacheEntry {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]proxy.ReflectionCacheEntry, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (a *Server) saveProtoSchemas(cfg proxy.ProtoSchemaConfig) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(a.protoSchemaPath(), b, 0o600)
}

func (a *Server) handleProtoConfig(w http.ResponseWriter, r *http.Request) {
	reg := a.srv.ProtoRegistry()
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, map[string]any{
			"config": reg.Config(),
			"status": reg.Status(),
		})
	case http.MethodPost:
		var cfg proxy.ProtoSchemaConfig
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024*1024)).Decode(&cfg); err != nil {
			writeJSON(w, 400, map[string]string{"error": a.tReq(r, i18n.KeyCoreProtoJsonErr, "err", err)})
			return
		}
		// 先落盘成功再提交内存状态，防止保存失败导致内存与磁盘不一致
		if err := a.saveProtoSchemas(cfg); err != nil {
			writeJSON(w, 500, map[string]string{"error": a.tReq(r, i18n.KeyCoreProtoSaveFail, "err", err)})
			return
		}
		st := reg.Load(cfg)
		a.broadcastConfigChanged("proto")
		writeJSON(w, 200, map[string]any{
			"ok":     true,
			"config": reg.Config(),
			"status": st,
		})
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
}

type protoDecodeReq struct {
	FlowID       string `json:"flowId"`
	BatchID      string `json:"batchId"`
	Side         string `json:"side"` // "req" | "resp"
	Message      string `json:"message"`
	RawB64       string `json:"rawB64"`
	RawHex       string `json:"rawHex"`
	RawText      string `json:"rawText"`
	Format       string `json:"format"` // auto | raw | grpc | grpc-web | grpc-web-text
	ContentType  string `json:"contentType"`
	GRPCEncoding string `json:"grpcEncoding"`
	Host         string `json:"host"`
	Path         string `json:"path"`
	OmitMessages bool   `json:"omitMessages"`
}

func (a *Server) handleProtoDecode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var req protoDecodeReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024*1024)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": a.tReq(r, i18n.KeyCoreProtoJsonErr, "err", err)})
		return
	}
	side := strings.ToLower(strings.TrimSpace(req.Side))
	if side != "req" {
		side = "resp"
	}

	var raw []byte
	var flowTrailers [][2]string
	var grpcStatus, grpcMessage string
	ct := strings.TrimSpace(req.ContentType)
	grpcEnc := strings.TrimSpace(req.GRPCEncoding)
	host := strings.TrimSpace(req.Host)
	path := strings.TrimSpace(req.Path)

	if req.RawHex != "" {
		cleaned := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == ':' || r == '-' {
				return -1
			}
			return r
		}, req.RawHex)
		b, err := hex.DecodeString(cleaned)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": a.tReq(r, i18n.KeyCoreProtoJsonErr, "err", err)})
			return
		}
		raw = b
	} else if req.RawText != "" {
		raw = []byte(req.RawText)
	} else if req.RawB64 != "" {
		cleaned := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
				return -1
			}
			return r
		}, req.RawB64)
		b, err := base64.StdEncoding.DecodeString(cleaned)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": a.tReq(r, i18n.KeyCoreProtoB64Fail, "err", err)})
			return
		}
		raw = b
	} else if req.FlowID != "" {
		var f *proxy.Flow
		bid := strings.TrimSpace(req.BatchID)
		if bid != "" && a.hist != nil {
			// FlowNoLock 免受当前批次 Save 持锁阻塞，并已填充 ReqBodyFile/RespBodyFile
			hf, err := a.hist.FlowNoLock(bid, req.FlowID)
			if err != nil {
				writeJSON(w, 404, map[string]string{"error": a.tReq(r, i18n.KeyCoreProtoHistNotFound)})
				return
			}
			f = hf
		} else {
			f = a.srv.FlowByID(req.FlowID)
		}
		if f == nil {
			writeJSON(w, 404, map[string]string{"error": a.tReq(r, i18n.KeyCoreProtoFlowNotFound)})
			return
		}
		if host == "" {
			host = f.Host
		}
		if path == "" {
			path = f.Path
		}
		if side == "req" {
			if ct == "" {
				ct = headerValue(f.ReqHeaders, "Content-Type")
			}
			if grpcEnc == "" {
				grpcEnc = headerValue(f.ReqHeaders, "Grpc-Encoding")
			}
			flowTrailers = f.ReqTrailers
			if bid != "" && a.hist != nil {
				raw = a.readHistoryFlowRawBytes(bid, f, "req")
			} else {
				raw = a.readFlowRawBytes(f, "req")
			}
		} else {
			if ct == "" {
				ct = f.RespContentType
				if ct == "" {
					ct = headerValue(f.RespHeaders, "Content-Type")
				}
			}
			if grpcEnc == "" {
				grpcEnc = headerValue(f.RespHeaders, "Grpc-Encoding")
			}
			flowTrailers = f.RespTrailers
			grpcStatus, grpcMessage = proxy.ExtractGRPCStatus(f.RespTrailers, f.RespHeaders)
			if bid != "" && a.hist != nil {
				raw = a.readHistoryFlowRawBytes(bid, f, "resp")
			} else {
				raw = a.readFlowRawBytes(f, "resp")
			}
		}
	}

	reg := a.srv.ProtoRegistry()
	var decoded *proxy.GRPCDecoded
	var err error
	if fmtName := strings.TrimSpace(req.Format); fmtName != "" {
		decoded, err = reg.DecodeWireWithFormat(raw, fmtName, grpcEnc, host, path, side, req.Message)
	} else {
		decoded, err = reg.DecodePayload(raw, ct, grpcEnc, host, path, side, req.Message)
	}
	var availMsgs []string
	if !req.OmitMessages {
		availMsgs = reg.Status().Messages
	}
	if err != nil {
		resp := map[string]any{
			"ok":    false,
			"error": err.Error(),
		}
		if availMsgs != nil {
			resp["availableMessages"] = availMsgs
		}
		writeJSON(w, 200, resp)
		return
	}
	// 合并 gRPC-Web Trailer 帧与 HTTP/2 Flow Trailers
	allTrailers := mergeProtoTrailers(decoded.Trailers, flowTrailers)
	if grpcStatus == "" && len(allTrailers) > 0 {
		grpcStatus, grpcMessage = proxy.ExtractGRPCStatus(allTrailers, nil)
	}
	resp := map[string]any{
		"ok":             true,
		"isGrpc":         decoded.IsGRPC,
		"isGrpcWeb":      decoded.IsGRPCWeb,
		"isGrpcWebText":  decoded.IsGRPCWebText,
		"grpcEncoding":   decoded.GRPCEncoding,
		"grpcStatus":     grpcStatus,
		"grpcStatusName": proxy.GRPCStatusName(grpcStatus),
		"grpcMessage":    grpcMessage,
		"frames":         decoded.Frames,
		"trailers":       allTrailers,
		"matchedBy":      decoded.MatchedBy,
		"warning":        decoded.Warning,
	}
	if !req.OmitMessages {
		resp["availableMessages"] = availMsgs
	}
	writeJSON(w, 200, resp)
}

func mergeProtoTrailers(a, b [][2]string) [][2]string {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	out := make([][2]string, 0, len(a)+len(b))
	seen := make(map[string]bool, len(a)+len(b))
	for _, kv := range append(append([][2]string{}, a...), b...) {
		key := strings.ToLower(kv[0]) + "=" + kv[1]
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, kv)
	}
	return out
}

func (a *Server) protoReflectionCachePath() string {
	p := a.configPath
	if p == "" {
		p = chooseConfigPath(a.certMgr)
	}
	dir := filepath.Dir(p)
	if dir == "" || dir == "." {
		dir = "."
	}
	return filepath.Join(dir, "proto_reflection_cache.json")
}

func (a *Server) commitReflectionCache(snap map[string]proxy.ReflectionCacheEntry, seq uint64) (proxy.ProtoRegistryStatus, error) {
	a.protoReflSaveMu.Lock()
	defer a.protoReflSaveMu.Unlock()
	if seq <= a.protoReflWritten {
		return a.srv.ProtoRegistry().Status(), nil
	}
	errSave := proxy.SaveReflectionCache(a.protoReflectionCachePath(), snap)
	descMap := proxy.ReflectionCacheToDescriptors(snap)
	st := a.srv.ProtoRegistry().SetReflectionFiles(descMap)
	a.protoReflWritten = seq
	return st, errSave
}

func (a *Server) handleProtoEncode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Message      string `json:"message"`
		JSON         string `json:"json"`
		Format       string `json:"format"` // raw | grpc | grpc-web | grpc-web-text
		GRPCEncoding string `json:"grpcEncoding"`
	}
	if !decodeJSONBody(w, r, 16*1024*1024, &req) {
		return
	}
	out, err := a.srv.ProtoRegistry().EncodePayload(req.Message, req.JSON, req.Format, req.GRPCEncoding)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	resp := map[string]any{
		"ok":     true,
		"size":   len(out),
		"rawHex": hex.EncodeToString(out),
		"rawB64": base64.StdEncoding.EncodeToString(out),
	}
	// 仅 grpc-web-text 为合法 Base64 文本，二进制格式不返回会触发 U+FFFD 替换的 rawText
	if strings.EqualFold(strings.TrimSpace(req.Format), "grpc-web-text") {
		resp["rawText"] = string(out)
	}
	writeJSON(w, 200, resp)
}

func (a *Server) handleProtoTree(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	reg := a.srv.ProtoRegistry()
	writeJSON(w, 200, map[string]any{
		"ok":     true,
		"tree":   reg.DescribeTree(),
		"status": reg.Status(),
	})
}

func (a *Server) handleProtoSample(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	sample, err := a.srv.ProtoRegistry().SampleJSON(req.Message)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "sample": sample})
}

func (a *Server) handleProtoMatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	host := strings.TrimSpace(r.URL.Query().Get("host"))
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	reqMsg, respMsg, matchedReq, matchedResp := a.srv.ProtoRegistry().MatchRule(host, path)
	writeJSON(w, 200, map[string]any{
		"ok":          true,
		"reqMessage":  reqMsg,
		"respMessage": respMsg,
		"matchedReq":  matchedReq,
		"matchedResp": matchedResp,
	})
}

func (a *Server) handleProtoReflection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	a.protoReflMu.Lock()
	list := make([]proxy.ReflectionCacheSummary, 0, len(a.protoReflCache))
	for _, entry := range a.protoReflCache {
		list = append(list, entry.Summary())
	}
	a.protoReflMu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].Target < list[j].Target })
	writeJSON(w, 200, map[string]any{"ok": true, "items": list})
}

func (a *Server) handleProtoReflectionFetch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Transport grpcclient.TransportOptions `json:"transport"`
	}
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	opts := req.Transport
	a.expandGRPCTransport(&opts)
	opts.Protocol = grpcclient.NormalizeProtocol(opts.Protocol)
	if opts.Protocol != "grpc-h2c" {
		opts.Protocol = "grpc"
	}
	scheme, hostPort, err := grpcclient.NormalizeTarget(opts.Target, opts.Protocol, false)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if u, perr := url.Parse(scheme + "://" + hostPort); perr == nil {
		if msg := selfLoopReason(u, r.Host); msg != "" {
			writeJSON(w, 200, map[string]any{"ok": false, "error": msg})
			return
		}
	}
	if opts.UseLocalProxy && strings.TrimSpace(opts.LocalProxyAddr) == "" {
		opts.LocalProxyAddr = a.localProxyAddr()
	}
	client, err := grpcclient.BuildHTTPClient(opts)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	defer client.CloseIdleConnections()
	timeout := 15 * time.Second
	if opts.TimeoutMs > 0 {
		timeout = time.Duration(opts.TimeoutMs) * time.Millisecond
	}
	entry, err := proxy.FetchReflection(r.Context(), client, proxy.ReflectionRequest{
		Target:   hostPort,
		Protocol: opts.Protocol,
		Metadata: grpcclient.ApplyAuthToMetadata(opts.Auth, opts.Metadata),
		Timeout:  timeout,
	})
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	a.protoReflMu.Lock()
	if a.protoReflCache == nil {
		a.protoReflCache = map[string]proxy.ReflectionCacheEntry{}
	}
	a.protoReflCache[entry.Target] = *entry
	a.protoReflSeq++
	seq := a.protoReflSeq
	snap := cloneReflectionCacheMap(a.protoReflCache)
	a.protoReflMu.Unlock()

	st, errSave := a.commitReflectionCache(snap, seq)
	a.broadcastConfigChanged("proto")
	writeJSON(w, 200, map[string]any{
		"ok":        true,
		"item":      entry.Summary(),
		"status":    st,
		"saveError": errString(errSave),
	})
}

func (a *Server) handleProtoReflectionDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Target string `json:"target"`
	}
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	target := strings.TrimSpace(req.Target)
	norm := target
	low := strings.ToLower(norm)
	if strings.HasPrefix(low, "https://") {
		norm = norm[len("https://"):]
	} else if strings.HasPrefix(low, "http://") {
		norm = norm[len("http://"):]
	}
	norm = strings.TrimRight(norm, "/")

	a.protoReflMu.Lock()
	delete(a.protoReflCache, target)
	if norm != "" && norm != target {
		delete(a.protoReflCache, norm)
	}
	a.protoReflSeq++
	seq := a.protoReflSeq
	snap := cloneReflectionCacheMap(a.protoReflCache)
	a.protoReflMu.Unlock()

	st, _ := a.commitReflectionCache(snap, seq)
	a.broadcastConfigChanged("proto")
	writeJSON(w, 200, map[string]any{"ok": true, "status": st})
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// readFlowRawBytes 优先从落盘原文件、其次从 base64 字段、最后从文本字段提取请求/响应原始字节。
func (a *Server) readFlowRawBytes(f *proxy.Flow, side string) []byte {
	const maxProtoDecodeBytes = 8 * 1024 * 1024
	if side == "req" {
		if p, ok := a.srv.ReqBodyFilePath(f.ID); ok {
			if b, err := readFilePrefix(p, maxProtoDecodeBytes); err == nil && len(b) > 0 {
				return b
			}
		}
		for _, b64 := range []string{f.ReqBodyRawB64, f.ReqBodyBase64} {
			if b64 != "" {
				if b, err := base64.StdEncoding.DecodeString(b64); err == nil {
					return b
				}
			}
		}
		return []byte(f.ReqBody)
	}
	if p, ok := a.srv.BodyFilePath(f.ID); ok {
		if b, err := readFilePrefix(p, maxProtoDecodeBytes); err == nil && len(b) > 0 {
			return b
		}
	}
	if f.RespBodyBase64 != "" {
		if b, err := base64.StdEncoding.DecodeString(f.RespBodyBase64); err == nil {
			return b
		}
	}
	return []byte(f.RespBody)
}

func readFilePrefix(path string, limit int64) ([]byte, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	return io.ReadAll(io.LimitReader(fh, limit))
}
