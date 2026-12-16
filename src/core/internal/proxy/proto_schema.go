package proxy

// Phase 3 A5：纯 Go `.proto` Schema 管理、自动匹配与动态结构化解码。
//
// 基于 github.com/bufbuild/protocompile + google.golang.org/protobuf/types/dynamicpb，
// 零外部 protoc 依赖，内置 protobuf Well-Known Types。
//
// 支持三级匹配策略：
// 1. 详情页临时下拉显式指定 Message（explicit）；
// 2. 用户配置的域名/路径/服务绑定规则（rule）；
// 3. 按 gRPC URL 路径 `/pkg.Service/Method` 自动查编译出的 MethodDescriptor（service，零配置生效）；
// 未命中任何 Schema 时自动降级为已解帧/已解压的 wire-format 字段树（wire）。

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/bufbuild/protocompile"
	"github.com/bufbuild/protocompile/linker"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// InlineProto 表示直接内联保存的 .proto 源码（便于免落盘导入或快速调试）。
type InlineProto struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// ProtoMatchRule 定义一条域名/路径 → Request/Response Message 的绑定规则。
type ProtoMatchRule struct {
	ID          string `json:"id"`
	Enabled     bool   `json:"enabled"`
	HostPattern string `json:"hostPattern,omitempty"` // 支持通配符，如 *.example.com；空=不限
	PathPattern string `json:"pathPattern,omitempty"` // 支持前后缀/通配符，如 /pkg.UserService/*；空=不限
	ReqMessage  string `json:"reqMessage,omitempty"`  // 如 pkg.LoginRequest
	RespMessage string `json:"respMessage,omitempty"` // 如 pkg.LoginResponse
}

// ProtoSchemaConfig 是 .proto 管理的可持久化配置。
type ProtoSchemaConfig struct {
	ImportPaths []string         `json:"importPaths"`
	Sources     []string         `json:"sources"` // .proto 文件或目录路径
	Inline      []InlineProto    `json:"inline,omitempty"`
	Rules       []ProtoMatchRule `json:"rules"`
}

// ProtoMethodSummary 描述一个已编译的 gRPC RPC 方法。
type ProtoMethodSummary struct {
	FullPath string `json:"fullPath"` // /pkg.Service/Method
	Input    string `json:"input"`
	Output   string `json:"output"`
}

// ProtoRegistryStatus 返回给 UI 的只读编译状态快照。
type ProtoRegistryStatus struct {
	FileCount int                  `json:"fileCount"`
	Messages  []string             `json:"messages"`
	Methods   []ProtoMethodSummary `json:"methods"`
	Errors    []string             `json:"errors,omitempty"`
}

// ProtoRegistry 维护编译后的 Message/Method 描述符索引（线程安全）。
type ProtoRegistry struct {
	mu       sync.RWMutex
	cfg      ProtoSchemaConfig
	messages map[string]protoreflect.MessageDescriptor
	methods  map[string]protoreflect.MethodDescriptor // key: "/pkg.Service/Method"
	status   ProtoRegistryStatus
}

func NewProtoRegistry() *ProtoRegistry {
	return &ProtoRegistry{
		messages: make(map[string]protoreflect.MessageDescriptor),
		methods:  make(map[string]protoreflect.MethodDescriptor),
	}
}

// Config 返回当前配置副本。
func (r *ProtoRegistry) Config() ProtoSchemaConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := ProtoSchemaConfig{
		ImportPaths: append([]string{}, r.cfg.ImportPaths...),
		Sources:     append([]string{}, r.cfg.Sources...),
		Inline:      append([]InlineProto{}, r.cfg.Inline...),
		Rules:       append([]ProtoMatchRule{}, r.cfg.Rules...),
	}
	return out
}

// Status 返回当前编译结果快照。
func (r *ProtoRegistry) Status() ProtoRegistryStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return ProtoRegistryStatus{
		FileCount: r.status.FileCount,
		Messages:  append([]string{}, r.status.Messages...),
		Methods:   append([]ProtoMethodSummary{}, r.status.Methods...),
		Errors:    append([]string{}, r.status.Errors...),
	}
}

// Load 编译配置中的全部 .proto 文件/目录与内联源码，刷新内存索引。
func (r *ProtoRegistry) Load(cfg ProtoSchemaConfig) ProtoRegistryStatus {
	cleanCfg := ProtoSchemaConfig{
		ImportPaths: cleanStringSlice(cfg.ImportPaths),
		Sources:     cleanStringSlice(cfg.Sources),
		Inline:      append([]InlineProto{}, cfg.Inline...),
		Rules:       append([]ProtoMatchRule{}, cfg.Rules...),
	}

	var errs []string
	// 收集所有 import 根路径与待编译的相对/虚拟文件名
	importDirs := make([]string, 0, len(cleanCfg.ImportPaths)+len(cleanCfg.Sources))
	dirSeen := map[string]bool{}
	addDir := func(d string) {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		low := strings.ToLower(abs)
		if !dirSeen[low] {
			dirSeen[low] = true
			importDirs = append(importDirs, abs)
		}
	}
	for _, p := range cleanCfg.ImportPaths {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			addDir(p)
		}
	}

	var compileFiles []string
	fileSeen := map[string]bool{}
	inlineFiles := make(map[string]string, len(cleanCfg.Inline))

	for _, inl := range cleanCfg.Inline {
		name := strings.TrimSpace(inl.Name)
		if name == "" || strings.TrimSpace(inl.Content) == "" {
			continue
		}
		if !strings.HasSuffix(name, ".proto") {
			name += ".proto"
		}
		inlineFiles[name] = inl.Content
		if !fileSeen[name] {
			fileSeen[name] = true
			compileFiles = append(compileFiles, name)
		}
	}

	for _, src := range cleanCfg.Sources {
		st, err := os.Stat(src)
		if err != nil {
			errs = append(errs, fmt.Sprintf("路径不可访问 %s: %v", src, err))
			continue
		}
		absSrc, aerr := filepath.Abs(src)
		if aerr != nil {
			absSrc = src
		}
		if st.IsDir() {
			addDir(absSrc)
			_ = filepath.WalkDir(absSrc, func(p string, d fs.DirEntry, werr error) error {
				if werr != nil || d.IsDir() {
					return nil
				}
				if strings.EqualFold(filepath.Ext(d.Name()), ".proto") {
					rel, rerr := filepath.Rel(absSrc, p)
					if rerr != nil {
						return nil
					}
					rel = filepath.ToSlash(rel)
					if !fileSeen[rel] {
						fileSeen[rel] = true
						compileFiles = append(compileFiles, rel)
					}
				}
				return nil
			})
		} else {
			parent := filepath.Dir(absSrc)
			addDir(parent)
			// 优先相对已配置的 importDirs 计算相对路径，保持 package/import 一致
			rel := filepath.Base(absSrc)
			for _, idir := range importDirs {
				if r2, rerr := filepath.Rel(idir, absSrc); rerr == nil && !strings.HasPrefix(r2, "..") {
					rel = filepath.ToSlash(r2)
					break
				}
			}
			if !fileSeen[rel] {
				fileSeen[rel] = true
				compileFiles = append(compileFiles, rel)
			}
		}
	}

	msgs := make(map[string]protoreflect.MessageDescriptor)
	meths := make(map[string]protoreflect.MethodDescriptor)
	fileCount := 0

	if len(compileFiles) > 0 {
		resolvers := []protocompile.Resolver{
			&protocompile.SourceResolver{
				ImportPaths: importDirs,
			},
		}
		if len(inlineFiles) > 0 {
			// 内联源码优先于磁盘（支持互相同名 import）
			resolvers = append([]protocompile.Resolver{
				&protocompile.SourceResolver{
					Accessor: protocompile.SourceAccessorFromMap(inlineFiles),
				},
			}, resolvers...)
		}
		compiler := protocompile.Compiler{
			Resolver: protocompile.WithStandardImports(protocompile.CompositeResolver(resolvers)),
		}
		linked, cerr := compiler.Compile(context.Background(), compileFiles...)
		if cerr != nil {
			// 若整批编译报错，逐文件尝试编译，避免单个坏 .proto 拖垮其余正常文件
			errs = append(errs, fmt.Sprintf("批量编译警告: %v", cerr))
			for _, cf := range compileFiles {
				one, oerr := compiler.Compile(context.Background(), cf)
				if oerr != nil {
					errs = append(errs, fmt.Sprintf("%s: %v", cf, oerr))
					continue
				}
				collectLinkedFiles(one, msgs, meths)
				fileCount += len(one)
			}
		} else {
			collectLinkedFiles(linked, msgs, meths)
			fileCount = len(linked)
		}
	}

	msgNames := make([]string, 0, len(msgs))
	for k := range msgs {
		msgNames = append(msgNames, k)
	}
	sort.Strings(msgNames)

	methList := make([]ProtoMethodSummary, 0, len(meths))
	for fullPath, md := range meths {
		methList = append(methList, ProtoMethodSummary{
			FullPath: fullPath,
			Input:    string(md.Input().FullName()),
			Output:   string(md.Output().FullName()),
		})
	}
	sort.Slice(methList, func(i, j int) bool { return methList[i].FullPath < methList[j].FullPath })

	status := ProtoRegistryStatus{
		FileCount: fileCount,
		Messages:  msgNames,
		Methods:   methList,
		Errors:    errs,
	}

	r.mu.Lock()
	r.cfg = cleanCfg
	r.messages = msgs
	r.methods = meths
	r.status = status
	r.mu.Unlock()
	return status
}

func collectLinkedFiles(files linker.Files, msgs map[string]protoreflect.MessageDescriptor, meths map[string]protoreflect.MethodDescriptor) {
	for _, fd := range files {
		collectMessages(fd.Messages(), msgs)
		svcs := fd.Services()
		for i := 0; i < svcs.Len(); i++ {
			svc := svcs.Get(i)
			ms := svc.Methods()
			for j := 0; j < ms.Len(); j++ {
				m := ms.Get(j)
				key := "/" + string(svc.FullName()) + "/" + string(m.Name())
				meths[key] = m
			}
		}
	}
}

func collectMessages(ms protoreflect.MessageDescriptors, out map[string]protoreflect.MessageDescriptor) {
	for i := 0; i < ms.Len(); i++ {
		md := ms.Get(i)
		if md.IsMapEntry() {
			continue
		}
		out[string(md.FullName())] = md
		if md.Messages().Len() > 0 {
			collectMessages(md.Messages(), out)
		}
	}
}

// ResolveMessage 按三级优先级为一次请求/响应挑选目标 MessageDescriptor。
// side = "req" | "resp"。
func (r *ProtoRegistry) ResolveMessage(host, path, side, explicitMsg string) (protoreflect.MessageDescriptor, string) {
	if r == nil {
		return nil, "wire"
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	// 1) 显式临时选择
	if name := strings.TrimSpace(explicitMsg); name != "" {
		if md, ok := r.messages[name]; ok {
			return md, "explicit"
		}
	}

	// 2) 用户绑定规则
	cleanHost := strings.ToLower(stripPort(host))
	for _, rule := range r.cfg.Rules {
		if !rule.Enabled {
			continue
		}
		if rule.HostPattern != "" && !protoWildcardMatch(strings.ToLower(rule.HostPattern), cleanHost) {
			continue
		}
		if rule.PathPattern != "" && !protoWildcardMatch(rule.PathPattern, path) {
			continue
		}
		want := rule.RespMessage
		if strings.EqualFold(side, "req") {
			want = rule.ReqMessage
		}
		if want != "" {
			if md, ok := r.messages[strings.TrimSpace(want)]; ok {
				return md, "rule"
			}
		}
	}

	// 3) gRPC Service/Method URL 路径自动匹配（/pkg.Service/Method）
	if md, ok := r.methods[path]; ok {
		if strings.EqualFold(side, "req") {
			return md.Input(), "service"
		}
		return md.Output(), "service"
	}
	return nil, "wire"
}

// DecodePayload 对一段原始负载（gRPC / gRPC-Web / 裸 Protobuf）执行解帧、解压并套用 .proto Schema 解码。
func (r *ProtoRegistry) DecodePayload(raw []byte, contentType, grpcEncoding, host, path, side, explicitMsg string) (*GRPCDecoded, error) {
	md, matchedBy := r.ResolveMessage(host, path, side, explicitMsg)

	if IsGRPCContentType(contentType) {
		res, err := DecodeGRPCFrames(raw, contentType, grpcEncoding)
		if err != nil {
			return nil, err
		}
		res.MatchedBy = matchedBy
		if md != nil {
			for i := range res.Frames {
				fr := &res.Frames[i]
				if fr.Error != "" {
					continue
				}
				if jv, derr := decodeWithDescriptor(fr.Payload, md); derr == nil {
					fr.MessageType = string(md.FullName())
					fr.SchemaMatched = true
					fr.JSON = jv
				} else if fr.Wire == nil {
					fr.Error = derr.Error()
				}
			}
		}
		return res, nil
	}

	// 裸 Protobuf（application/x-protobuf / application/protobuf / octet-stream）
	res := &GRPCDecoded{
		IsGRPC:    false,
		MatchedBy: matchedBy,
	}
	fr := GRPCFrame{
		Index:       0,
		RawSize:     len(raw),
		DecodedSize: len(raw),
		Payload:     raw,
	}
	if md != nil {
		if jv, err := decodeWithDescriptor(raw, md); err == nil {
			fr.MessageType = string(md.FullName())
			fr.SchemaMatched = true
			fr.JSON = jv
		} else {
			fr.Error = fmt.Sprintf("按 %s 解码失败: %v", md.FullName(), err)
		}
	}
	if wv, werr := DecodeProtobufWire(raw, 0); werr == nil {
		fr.Wire = wv
	} else if fr.JSON == nil && fr.Error == "" {
		fr.Error = fmt.Sprintf("wire format 解析失败: %v", werr)
	}
	res.Frames = []GRPCFrame{fr}
	return res, nil
}

func decodeWithDescriptor(payload []byte, md protoreflect.MessageDescriptor) (any, error) {
	msg := dynamicpb.NewMessage(md)
	if err := proto.Unmarshal(payload, msg); err != nil {
		return nil, err
	}
	jb, err := protojson.MarshalOptions{
		UseProtoNames:   true,
		EmitUnpopulated: false,
	}.Marshal(msg)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(jb, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func cleanStringSlice(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// protoWildcardMatch 简单通配符匹配（支持 * 与 ?）。
func protoWildcardMatch(pattern, s string) bool {
	if pattern == "" || pattern == "*" {
		return true
	}
	px, sx := 0, 0
	starIdx, matchIdx := -1, 0
	for sx < len(s) {
		if px < len(pattern) && (pattern[px] == '?' || pattern[px] == s[sx]) {
			px++
			sx++
		} else if px < len(pattern) && pattern[px] == '*' {
			starIdx = px
			matchIdx = sx
			px++
		} else if starIdx != -1 {
			px = starIdx + 1
			matchIdx++
			sx = matchIdx
		} else {
			return false
		}
	}
	for px < len(pattern) && pattern[px] == '*' {
		px++
	}
	return px == len(pattern)
}
