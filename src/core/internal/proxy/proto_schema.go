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
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bufbuild/protocompile"
	"github.com/bufbuild/protocompile/linker"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

// InlineProto 表示直接内联保存的 .proto 源码（便于免落盘导入或快速调试）。
type InlineProto struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// InlineDescriptor 表示通过拖拽或导入保存的二进制 FileDescriptorSet（.desc / .binpb / .protoset，Base64 编码）。
type InlineDescriptor struct {
	Name    string `json:"name"`
	DataB64 string `json:"dataB64"`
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
	ImportPaths []string           `json:"importPaths"`
	Sources     []string           `json:"sources"` // .proto / .desc / .binpb / .protoset 文件或目录路径
	Inline      []InlineProto      `json:"inline,omitempty"`
	Descriptors []InlineDescriptor `json:"descriptors,omitempty"`
	Rules       []ProtoMatchRule   `json:"rules"`
}

// ProtoMethodSummary 描述一个已编译的 gRPC RPC 方法。
type ProtoMethodSummary struct {
	FullPath        string `json:"fullPath"` // /pkg.Service/Method
	Service         string `json:"service"`
	Method          string `json:"method"`
	Input           string `json:"input"`
	Output          string `json:"output"`
	ClientStreaming bool   `json:"clientStreaming,omitempty"`
	ServerStreaming bool   `json:"serverStreaming,omitempty"`
	CallType        string `json:"callType"` // unary | server_stream | client_stream | bidi_stream
	Source          string `json:"source,omitempty"`
}

// ProtoFieldTree 描述一个 Message 字段的结构元数据，供 /protobuf 结构浏览展示。
type ProtoFieldTree struct {
	Number      int32    `json:"number"`
	Name        string   `json:"name"`
	JSONName    string   `json:"jsonName"`
	Type        string   `json:"type"`
	Cardinality string   `json:"cardinality"` // optional | required | repeated
	IsMap       bool     `json:"isMap,omitempty"`
	MapKey      string   `json:"mapKey,omitempty"`
	MapValue    string   `json:"mapValue,omitempty"`
	Oneof       string   `json:"oneof,omitempty"`
	EnumValues  []string `json:"enumValues,omitempty"`
}

// ProtoMessageTree 描述一个已加载 Message 的完整字段列表。
type ProtoMessageTree struct {
	FullName string           `json:"fullName"`
	Source   string           `json:"source"`
	Fields   []ProtoFieldTree `json:"fields"`
}

// ProtoServiceTree 描述一个已加载 Service 及其方法列表。
type ProtoServiceTree struct {
	FullName string               `json:"fullName"`
	Source   string               `json:"source"`
	Methods  []ProtoMethodSummary `json:"methods"`
}

// ProtoTree 返回按 Service 和 Message 组织的完整 Schema 结构树。
type ProtoTree struct {
	Services []ProtoServiceTree `json:"services"`
	Messages []ProtoMessageTree `json:"messages"`
}

// ProtoRegistryStatus 返回给 UI 的只读编译状态快照。
type ProtoRegistryStatus struct {
	FileCount int                  `json:"fileCount"`
	Messages  []string             `json:"messages"`
	Methods   []ProtoMethodSummary `json:"methods"`
	Errors    []string             `json:"errors,omitempty"`
}

// ProtoRegistry 维护编译后的 Message/Method 描述符索引（线程安全）。
// rebuildMu 串行化配置加载与反射缓存合并，消除并发 Lost Update 竞态。
type ProtoRegistry struct {
	rebuildMu    sync.Mutex
	mu           sync.RWMutex
	cfg          ProtoSchemaConfig
	reflected    map[string][]*descriptorpb.FileDescriptorProto
	messages     map[string]protoreflect.MessageDescriptor
	methods      map[string]protoreflect.MethodDescriptor // key: "/pkg.Service/Method"
	msgSource    map[string]string
	methodSource map[string]string
	status       ProtoRegistryStatus
}

func NewProtoRegistry() *ProtoRegistry {
	return &ProtoRegistry{
		reflected:    make(map[string][]*descriptorpb.FileDescriptorProto),
		messages:     make(map[string]protoreflect.MessageDescriptor),
		methods:      make(map[string]protoreflect.MethodDescriptor),
		msgSource:    make(map[string]string),
		methodSource: make(map[string]string),
	}
}

func methodCallType(md protoreflect.MethodDescriptor) string {
	cs := md.IsStreamingClient()
	ss := md.IsStreamingServer()
	switch {
	case cs && ss:
		return "bidi_stream"
	case ss:
		return "server_stream"
	case cs:
		return "client_stream"
	default:
		return "unary"
	}
}

func summarizeMethod(fullPath string, md protoreflect.MethodDescriptor, source string) ProtoMethodSummary {
	svc := ""
	if p, ok := md.Parent().(protoreflect.ServiceDescriptor); ok {
		svc = string(p.FullName())
	}
	return ProtoMethodSummary{
		FullPath:        fullPath,
		Service:         svc,
		Method:          string(md.Name()),
		Input:           string(md.Input().FullName()),
		Output:          string(md.Output().FullName()),
		ClientStreaming: md.IsStreamingClient(),
		ServerStreaming: md.IsStreamingServer(),
		CallType:        methodCallType(md),
		Source:          source,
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
		Descriptors: append([]InlineDescriptor{}, r.cfg.Descriptors...),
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

// Load 编译配置中的全部 .proto / 描述符集与内联源码，并与已缓存的 Reflection 描述符合并刷新索引。
func (r *ProtoRegistry) Load(cfg ProtoSchemaConfig) ProtoRegistryStatus {
	r.rebuildMu.Lock()
	defer r.rebuildMu.Unlock()
	cleanCfg := cloneProtoSchemaConfig(cfg)
	r.mu.RLock()
	reflSnap := cloneReflectedMap(r.reflected)
	r.mu.RUnlock()
	return r.rebuild(cleanCfg, reflSnap)
}

// Init 一次性加载配置与反射缓存（启动期仅触发单次 rebuild）。
func (r *ProtoRegistry) Init(cfg ProtoSchemaConfig, reflected map[string][]*descriptorpb.FileDescriptorProto) ProtoRegistryStatus {
	r.rebuildMu.Lock()
	defer r.rebuildMu.Unlock()
	return r.rebuild(cloneProtoSchemaConfig(cfg), cloneReflectedMap(reflected))
}

// SetReflectionFiles 更新按目标地址索引的 Reflection FileDescriptorProto 缓存并重建索引。
func (r *ProtoRegistry) SetReflectionFiles(byTarget map[string][]*descriptorpb.FileDescriptorProto) ProtoRegistryStatus {
	r.rebuildMu.Lock()
	defer r.rebuildMu.Unlock()
	r.mu.RLock()
	cfgSnap := cloneProtoSchemaConfig(r.cfg)
	r.mu.RUnlock()
	return r.rebuild(cfgSnap, cloneReflectedMap(byTarget))
}

func cloneProtoSchemaConfig(cfg ProtoSchemaConfig) ProtoSchemaConfig {
	return ProtoSchemaConfig{
		ImportPaths: cleanStringSlice(cfg.ImportPaths),
		Sources:     cleanStringSlice(cfg.Sources),
		Inline:      append([]InlineProto{}, cfg.Inline...),
		Descriptors: append([]InlineDescriptor{}, cfg.Descriptors...),
		Rules:       append([]ProtoMatchRule{}, cfg.Rules...),
	}
}

func cloneReflectedMap(in map[string][]*descriptorpb.FileDescriptorProto) map[string][]*descriptorpb.FileDescriptorProto {
	out := make(map[string][]*descriptorpb.FileDescriptorProto, len(in))
	for k, list := range in {
		cp := make([]*descriptorpb.FileDescriptorProto, 0, len(list))
		for _, f := range list {
			if f != nil {
				cp = append(cp, proto.Clone(f).(*descriptorpb.FileDescriptorProto))
			}
		}
		if len(cp) > 0 {
			out[k] = cp
		}
	}
	return out
}

func (r *ProtoRegistry) rebuild(cleanCfg ProtoSchemaConfig, reflected map[string][]*descriptorpb.FileDescriptorProto) ProtoRegistryStatus {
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
	var descFiles []string
	fileSeen := map[string]bool{}
	descSeen := map[string]bool{}
	inlineFiles := make(map[string]string, len(cleanCfg.Inline))
	isDescExt := func(name string) bool {
		ext := strings.ToLower(filepath.Ext(name))
		return ext == ".desc" || ext == ".binpb" || ext == ".pb" || ext == ".protoset"
	}

	for _, inl := range cleanCfg.Inline {
		name := strings.ReplaceAll(strings.TrimSpace(inl.Name), "\\", "/")
		if name == "" || strings.TrimSpace(inl.Content) == "" {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(name), ".proto") {
			name += ".proto"
		}
		inlineFiles[name] = inl.Content
		key := strings.ToLower(name)
		if !fileSeen[key] {
			fileSeen[key] = true
			compileFiles = append(compileFiles, name)
		}
	}

	const maxWalkProtoFiles = 2000
	walkedCount := 0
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
				if walkedCount >= maxWalkProtoFiles {
					return fs.SkipAll
				}
				if isDescExt(d.Name()) {
					low := strings.ToLower(p)
					if !descSeen[low] {
						descSeen[low] = true
						descFiles = append(descFiles, p)
						walkedCount++
					}
					return nil
				}
				if strings.EqualFold(filepath.Ext(d.Name()), ".proto") {
					rel, rerr := filepath.Rel(absSrc, p)
					if rerr != nil {
						return nil
					}
					rel = filepath.ToSlash(rel)
					absKey := strings.ToLower(rel)
					if !fileSeen[absKey] {
						fileSeen[absKey] = true
						compileFiles = append(compileFiles, rel)
						walkedCount++
					}
				}
				return nil
			})
			if walkedCount >= maxWalkProtoFiles {
				errs = append(errs, fmt.Sprintf("proto file scan limit (%d) reached; truncated", maxWalkProtoFiles))
			}
		} else if isDescExt(absSrc) {
			low := strings.ToLower(absSrc)
			if !descSeen[low] {
				descSeen[low] = true
				descFiles = append(descFiles, absSrc)
			}
		} else {
			parent := filepath.Dir(absSrc)
			addDir(parent)
			rel := filepath.Base(absSrc)
			for _, idir := range importDirs {
				if r2, rerr := filepath.Rel(idir, absSrc); rerr == nil && r2 != ".." && !strings.HasPrefix(r2, ".."+string(filepath.Separator)) {
					rel = filepath.ToSlash(r2)
					break
				}
			}
			key := strings.ToLower(rel)
			if !fileSeen[key] {
				fileSeen[key] = true
				compileFiles = append(compileFiles, rel)
			}
		}
	}

	msgs := make(map[string]protoreflect.MessageDescriptor)
	meths := make(map[string]protoreflect.MethodDescriptor)
	msgSrc := make(map[string]string)
	methSrc := make(map[string]string)
	fileCount := 0
	countedPaths := make(map[string]bool)

	if len(compileFiles) > 0 {
		resolvers := []protocompile.Resolver{
			&protocompile.SourceResolver{
				ImportPaths: importDirs,
			},
		}
		if len(inlineFiles) > 0 {
			resolvers = append([]protocompile.Resolver{
				&protocompile.SourceResolver{
					Accessor: protocompile.SourceAccessorFromMap(inlineFiles),
				},
			}, resolvers...)
		}
		compiler := protocompile.Compiler{
			Resolver: protocompile.WithStandardImports(protocompile.CompositeResolver(resolvers)),
		}
		compileCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		linked, cerr := compiler.Compile(compileCtx, compileFiles...)
		if cerr != nil {
			errs = append(errs, fmt.Sprintf("批量编译警告: %v", cerr))
			for _, cf := range compileFiles {
				if compileCtx.Err() != nil {
					errs = append(errs, fmt.Sprintf("compile timeout: %v", compileCtx.Err()))
					break
				}
				one, oerr := compiler.Compile(compileCtx, cf)
				if oerr != nil {
					errs = append(errs, fmt.Sprintf("%s: %v", cf, oerr))
					continue
				}
				srcTag := "local"
				if _, isInline := inlineFiles[cf]; isInline {
					srcTag = "inline"
				}
				collectLinkedFilesWithSource(one, msgs, meths, msgSrc, methSrc, srcTag, inlineFiles)
				for _, fd := range one {
					if !countedPaths[fd.Path()] {
						countedPaths[fd.Path()] = true
						fileCount++
					}
				}
			}
		} else {
			collectLinkedFilesWithSource(linked, msgs, meths, msgSrc, methSrc, "local", inlineFiles)
			for _, fd := range linked {
				if !countedPaths[fd.Path()] {
					countedPaths[fd.Path()] = true
					fileCount++
				}
			}
		}
		cancel()
	}

	buildDescriptorFiles := func(dedup []*descriptorpb.FileDescriptorProto) (*protoregistry.Files, error) {
		files, ferr := protodesc.FileOptions{AllowUnresolvable: true}.NewFiles(&descriptorpb.FileDescriptorSet{File: dedup})
		if ferr == nil {
			return files, nil
		}
		// 回退逐个拓扑注册（按依赖顺序多轮重试，避免 map 随机序丢弃被依赖文件）
		var regFiles protoregistry.Files
		remaining := append([]*descriptorpb.FileDescriptorProto{}, dedup...)
		for len(remaining) > 0 {
			progress := false
			next := remaining[:0]
			for _, fdp := range remaining {
				if fd, derr := protodesc.NewFile(fdp, &regFiles); derr == nil {
					_ = regFiles.RegisterFile(fd)
					progress = true
				} else if fd2, derr2 := protodesc.NewFile(fdp, protoregistry.GlobalFiles); derr2 == nil {
					_ = regFiles.RegisterFile(fd2)
					progress = true
				} else {
					next = append(next, fdp)
				}
			}
			if !progress {
				break
			}
			remaining = next
		}
		return &regFiles, ferr
	}

	// 加载磁盘与内联二进制 FileDescriptorSet (.desc / .binpb / .pb / .protoset)
	loadDescriptorSetBytes := func(label string, raw []byte) {
		var fds descriptorpb.FileDescriptorSet
		uerr := proto.Unmarshal(raw, &fds)
		validFDS := uerr == nil && len(fds.File) > 0 && func() bool {
			for _, f := range fds.File {
				if f != nil && f.GetName() != "" {
					return true
				}
			}
			return false
		}()
		if !validFDS {
			var single descriptorpb.FileDescriptorProto
			if uerr2 := proto.Unmarshal(raw, &single); uerr2 == nil && single.GetName() != "" {
				fds.File = []*descriptorpb.FileDescriptorProto{&single}
			} else if uerr != nil {
				errs = append(errs, fmt.Sprintf("descriptor(%s): %v", label, uerr))
				return
			} else {
				errs = append(errs, fmt.Sprintf("descriptor(%s): empty FileDescriptorSet", label))
				return
			}
		}
		seenFD := make(map[string]*descriptorpb.FileDescriptorProto, len(fds.File))
		dedup := make([]*descriptorpb.FileDescriptorProto, 0, len(fds.File))
		for _, fdp := range fds.File {
			if fdp != nil && fdp.GetName() != "" && seenFD[fdp.GetName()] == nil {
				seenFD[fdp.GetName()] = fdp
				dedup = append(dedup, fdp)
			}
		}
		files, ferr := buildDescriptorFiles(dedup)
		if ferr != nil && files.NumFiles() == 0 {
			errs = append(errs, fmt.Sprintf("descriptor(%s): %v", label, ferr))
			return
		}
		srcTag := "descriptor:" + label
		files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
			if !countedPaths[fd.Path()] {
				countedPaths[fd.Path()] = true
				fileCount++
			}
			collectFileDescriptor(fd, msgs, meths, msgSrc, methSrc, srcTag, false)
			return true
		})
	}
	for _, dp := range descFiles {
		raw, rerr := os.ReadFile(dp)
		if rerr != nil {
			errs = append(errs, fmt.Sprintf("descriptor(%s): %v", filepath.Base(dp), rerr))
			continue
		}
		loadDescriptorSetBytes(filepath.Base(dp), raw)
	}
	for _, inlDesc := range cleanCfg.Descriptors {
		name := strings.TrimSpace(inlDesc.Name)
		if name == "" || strings.TrimSpace(inlDesc.DataB64) == "" {
			continue
		}
		cleanedB64 := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
				return -1
			}
			return r
		}, inlDesc.DataB64)
		raw, derr := base64.StdEncoding.DecodeString(cleanedB64)
		if derr != nil {
			errs = append(errs, fmt.Sprintf("descriptor(%s): base64 decode failed: %v", name, derr))
			continue
		}
		loadDescriptorSetBytes(name, raw)
	}

	// 合并 Reflection 描述符：本地/内联优先，不覆盖同名定义
	if len(reflected) > 0 {
		targets := make([]string, 0, len(reflected))
		for t := range reflected {
			targets = append(targets, t)
		}
		sort.Strings(targets)
		for _, target := range targets {
			fdList := reflected[target]
			if len(fdList) == 0 {
				continue
			}
			seenFD := make(map[string]*descriptorpb.FileDescriptorProto, len(fdList))
			for _, fdp := range fdList {
				if fdp != nil && fdp.GetName() != "" {
					seenFD[fdp.GetName()] = fdp
				}
			}
			fdNames := make([]string, 0, len(seenFD))
			for n := range seenFD {
				fdNames = append(fdNames, n)
			}
			sort.Strings(fdNames)
			dedup := make([]*descriptorpb.FileDescriptorProto, 0, len(fdNames))
			for _, n := range fdNames {
				dedup = append(dedup, seenFD[n])
			}
			files, ferr := buildDescriptorFiles(dedup)
			if ferr != nil && files.NumFiles() == 0 {
				errs = append(errs, fmt.Sprintf("reflection(%s): %v", target, ferr))
				continue
			}
			srcTag := "reflection:" + target
			files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
				if !countedPaths[fd.Path()] {
					countedPaths[fd.Path()] = true
					fileCount++
				}
				collectFileDescriptor(fd, msgs, meths, msgSrc, methSrc, srcTag, false)
				return true
			})
		}
	}

	msgNames := make([]string, 0, len(msgs))
	for k := range msgs {
		msgNames = append(msgNames, k)
	}
	sort.Strings(msgNames)

	methList := make([]ProtoMethodSummary, 0, len(meths))
	for fullPath, md := range meths {
		methList = append(methList, summarizeMethod(fullPath, md, methSrc[fullPath]))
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
	r.reflected = reflected
	r.messages = msgs
	r.methods = meths
	r.msgSource = msgSrc
	r.methodSource = methSrc
	r.status = status
	r.mu.Unlock()
	return status
}

func collectLinkedFilesWithSource(
	files linker.Files,
	msgs map[string]protoreflect.MessageDescriptor,
	meths map[string]protoreflect.MethodDescriptor,
	msgSrc map[string]string,
	methSrc map[string]string,
	defaultSrc string,
	inlineFiles map[string]string,
) {
	for _, fd := range files {
		srcTag := defaultSrc
		if _, isInline := inlineFiles[fd.Path()]; isInline {
			srcTag = "inline"
		}
		collectFileDescriptor(fd, msgs, meths, msgSrc, methSrc, srcTag, true)
	}
}

func collectFileDescriptor(
	fd protoreflect.FileDescriptor,
	msgs map[string]protoreflect.MessageDescriptor,
	meths map[string]protoreflect.MethodDescriptor,
	msgSrc map[string]string,
	methSrc map[string]string,
	srcTag string,
	overwrite bool,
) {
	collectMessagesWithSource(fd.Messages(), msgs, msgSrc, srcTag, overwrite)
	svcs := fd.Services()
	for i := 0; i < svcs.Len(); i++ {
		svc := svcs.Get(i)
		ms := svc.Methods()
		for j := 0; j < ms.Len(); j++ {
			m := ms.Get(j)
			key := "/" + string(svc.FullName()) + "/" + string(m.Name())
			if overwrite || meths[key] == nil {
				meths[key] = m
				methSrc[key] = srcTag
			}
		}
	}
}

func collectMessagesWithSource(
	ms protoreflect.MessageDescriptors,
	out map[string]protoreflect.MessageDescriptor,
	outSrc map[string]string,
	srcTag string,
	overwrite bool,
) {
	for i := 0; i < ms.Len(); i++ {
		md := ms.Get(i)
		if md.IsMapEntry() {
			continue
		}
		name := string(md.FullName())
		if overwrite || out[name] == nil {
			out[name] = md
			outSrc[name] = srcTag
		}
		if md.Messages().Len() > 0 {
			collectMessagesWithSource(md.Messages(), out, outSrc, srcTag, overwrite)
		}
	}
}

// MethodDescriptor 返回指定 /pkg.Service/Method 的描述符。
func (r *ProtoRegistry) MethodDescriptor(fullPath string) (protoreflect.MethodDescriptor, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	md, ok := r.methods[strings.TrimSpace(fullPath)]
	return md, ok
}

// MessageDescriptor 返回指定 Message 全限定名的描述符。
func (r *ProtoRegistry) MessageDescriptor(name string) (protoreflect.MessageDescriptor, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	md, ok := r.messages[strings.TrimSpace(name)]
	return md, ok
}

// EncodePayload 将 JSON 文本按指定 Message 编码为裸 Protobuf / gRPC 5B 帧 / gRPC-Web / gRPC-Web-Text。
func (r *ProtoRegistry) EncodePayload(messageName, jsonText, format, grpcEncoding string) ([]byte, error) {
	wire, err := r.MarshalJSONToWire(messageName, jsonText)
	if err != nil {
		return nil, err
	}
	return EncodeGRPCFrame(wire, format, grpcEncoding)
}

func (r *ProtoRegistry) protoJSONResolver() *protoregistry.Types {
	if r == nil {
		return protoregistry.GlobalTypes
	}
	r.mu.RLock()
	types := new(protoregistry.Types)
	for _, md := range r.messages {
		_ = types.RegisterMessage(dynamicpb.NewMessageType(md))
	}
	r.mu.RUnlock()
	return types
}

// MarshalJSONToWire 将 JSON 文本按指定 Message 序列化为裸 Protobuf 二进制。
func (r *ProtoRegistry) MarshalJSONToWire(messageName, jsonText string) ([]byte, error) {
	md, ok := r.MessageDescriptor(messageName)
	if !ok || md == nil {
		return nil, fmt.Errorf("message schema not found: %s", messageName)
	}
	trimmed := strings.TrimSpace(jsonText)
	if trimmed == "" {
		trimmed = "{}"
	}
	msg := dynamicpb.NewMessage(md)
	opts := protojson.UnmarshalOptions{
		DiscardUnknown: false,
		Resolver:       r.protoJSONResolver(),
	}
	if err := opts.Unmarshal([]byte(trimmed), msg); err != nil {
		return nil, fmt.Errorf("encode JSON to %s failed: %w", messageName, err)
	}
	return proto.Marshal(msg)
}

// DecodeMessageWithDescriptor 使用指定 MessageDescriptor 将裸字节解为 JSON 对象。
func DecodeMessageWithDescriptor(payload []byte, md protoreflect.MessageDescriptor) (any, error) {
	return decodeWithDescriptorResolver(payload, md, nil)
}

func looksLikeGRPCFrameStream(raw []byte) bool {
	if len(raw) < 5 {
		return false
	}
	off := 0
	frames := 0
	for off < len(raw) {
		if off+5 > len(raw) {
			return false
		}
		flag := raw[off]
		if flag != 0x00 && flag != 0x01 && flag != 0x80 && flag != 0x81 {
			return false
		}
		ln := uint64(binary.BigEndian.Uint32(raw[off+1 : off+5]))
		off += 5
		if uint64(len(raw)-off) < ln {
			return false
		}
		off += int(ln)
		frames++
		if frames > MaxGRPCFrames {
			break
		}
	}
	return frames > 0 && off == len(raw)
}

// DecodeWireWithFormat 支持在编解码实验室中显式指定帧格式（auto|raw|grpc|grpc-web|grpc-web-text）。
func (r *ProtoRegistry) DecodeWireWithFormat(raw []byte, format, grpcEncoding, host, path, side, explicitMsg string) (*GRPCDecoded, error) {
	fmtLower := strings.ToLower(strings.TrimSpace(format))
	ct := ""
	switch fmtLower {
	case "grpc":
		ct = "application/grpc+proto"
	case "grpc-web":
		ct = "application/grpc-web+proto"
	case "grpc-web-text":
		ct = "application/grpc-web-text+proto"
	case "raw":
		ct = "application/x-protobuf"
	default:
		// auto: 仅做轻量 5B 帧头合法性扫描探测，避免无谓双倍解压与 Wire 解码
		if looksLikeGRPCFrameStream(raw) {
			ct = "application/grpc+proto"
		} else {
			ct = "application/x-protobuf"
		}
	}
	return r.DecodePayload(raw, ct, grpcEncoding, host, path, side, explicitMsg)
}

// DescribeTree 导出按 Service 与 Message 分组的完整结构树，供前端结构浏览与 gRPC 服务树使用。
func (r *ProtoRegistry) DescribeTree() ProtoTree {
	if r == nil {
		return ProtoTree{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	svcMap := make(map[string]*ProtoServiceTree)
	for fullPath, md := range r.methods {
		svcName := ""
		if p, ok := md.Parent().(protoreflect.ServiceDescriptor); ok {
			svcName = string(p.FullName())
		}
		if svcName == "" {
			continue
		}
		src := r.methodSource[fullPath]
		st := svcMap[svcName]
		if st == nil {
			st = &ProtoServiceTree{FullName: svcName, Source: src}
			svcMap[svcName] = st
		}
		st.Methods = append(st.Methods, summarizeMethod(fullPath, md, src))
	}
	services := make([]ProtoServiceTree, 0, len(svcMap))
	for _, st := range svcMap {
		sort.Slice(st.Methods, func(i, j int) bool { return st.Methods[i].FullPath < st.Methods[j].FullPath })
		services = append(services, *st)
	}
	sort.Slice(services, func(i, j int) bool { return services[i].FullName < services[j].FullName })

	msgNames := make([]string, 0, len(r.messages))
	for k := range r.messages {
		msgNames = append(msgNames, k)
	}
	sort.Strings(msgNames)
	messages := make([]ProtoMessageTree, 0, len(msgNames))
	for _, name := range msgNames {
		md := r.messages[name]
		mt := ProtoMessageTree{
			FullName: name,
			Source:   r.msgSource[name],
			Fields:   describeFields(md),
		}
		messages = append(messages, mt)
	}
	return ProtoTree{
		Services: services,
		Messages: messages,
	}
}

func describeFields(md protoreflect.MessageDescriptor) []ProtoFieldTree {
	fds := md.Fields()
	out := make([]ProtoFieldTree, 0, fds.Len())
	for i := 0; i < fds.Len(); i++ {
		fd := fds.Get(i)
		ft := ProtoFieldTree{
			Number:      int32(fd.Number()),
			Name:        string(fd.Name()),
			JSONName:    fd.JSONName(),
			Type:        fieldTypeLabel(fd),
			Cardinality: fd.Cardinality().String(),
		}
		if fd.IsMap() {
			ft.IsMap = true
			ft.MapKey = fieldTypeLabel(fd.MapKey())
			ft.MapValue = fieldTypeLabel(fd.MapValue())
			ft.Type = fmt.Sprintf("map<%s, %s>", ft.MapKey, ft.MapValue)
		}
		if od := fd.ContainingOneof(); od != nil && !od.IsSynthetic() {
			ft.Oneof = string(od.Name())
		}
		if fd.Kind() == protoreflect.EnumKind && fd.Enum() != nil {
			evs := fd.Enum().Values()
			for j := 0; j < evs.Len(); j++ {
				ft.EnumValues = append(ft.EnumValues, string(evs.Get(j).Name()))
			}
		}
		out = append(out, ft)
	}
	return out
}

func fieldTypeLabel(fd protoreflect.FieldDescriptor) string {
	switch fd.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		if fd.Message() != nil {
			return string(fd.Message().FullName())
		}
	case protoreflect.EnumKind:
		if fd.Enum() != nil {
			return string(fd.Enum().FullName())
		}
	}
	return fd.Kind().String()
}

// SampleJSON 为指定 Message 生成带合理默认值的示例 JSON（带深度上限防自递归）。
func (r *ProtoRegistry) SampleJSON(messageName string) (string, error) {
	md, ok := r.MessageDescriptor(messageName)
	if !ok || md == nil {
		return "", fmt.Errorf("message schema not found: %s", messageName)
	}
	val := sampleMessageValue(md, 0)
	b, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func sampleMessageValue(md protoreflect.MessageDescriptor, depth int) any {
	if md == nil {
		return map[string]any{}
	}
	switch string(md.FullName()) {
	case "google.protobuf.Timestamp":
		return "2026-01-01T00:00:00Z"
	case "google.protobuf.Duration":
		return "1.5s"
	case "google.protobuf.Empty":
		return map[string]any{}
	case "google.protobuf.Any":
		return map[string]any{"@type": "type.googleapis.com/google.protobuf.Empty"}
	case "google.protobuf.FieldMask":
		return ""
	case "google.protobuf.ListValue":
		return []any{}
	case "google.protobuf.NullValue":
		return nil
	case "google.protobuf.Struct":
		return map[string]any{"key": "value"}
	case "google.protobuf.Value":
		return "value"
	case "google.protobuf.StringValue":
		return "string"
	case "google.protobuf.BoolValue":
		return true
	case "google.protobuf.Int32Value", "google.protobuf.UInt32Value":
		return 0
	case "google.protobuf.Int64Value", "google.protobuf.UInt64Value":
		return "0"
	case "google.protobuf.FloatValue", "google.protobuf.DoubleValue":
		return 0.0
	case "google.protobuf.BytesValue":
		return ""
	}
	if depth > 4 {
		return map[string]any{}
	}
	out := make(map[string]any)
	oneofSeen := make(map[string]bool)
	fds := md.Fields()
	for i := 0; i < fds.Len(); i++ {
		fd := fds.Get(i)
		if od := fd.ContainingOneof(); od != nil && !od.IsSynthetic() {
			oname := string(od.Name())
			if oneofSeen[oname] {
				continue
			}
			oneofSeen[oname] = true
		}
		name := string(fd.Name())
		if fd.IsMap() {
			mk := "key"
			if fd.MapKey().Kind() == protoreflect.BoolKind {
				mk = "true"
			} else if fd.MapKey().Kind() != protoreflect.StringKind {
				mk = "1"
			}
			out[name] = map[string]any{mk: sampleFieldScalar(fd.MapValue(), depth+1)}
			continue
		}
		v := sampleFieldScalar(fd, depth+1)
		if fd.IsList() {
			out[name] = []any{v}
		} else {
			out[name] = v
		}
	}
	return out
}

func sampleFieldScalar(fd protoreflect.FieldDescriptor, depth int) any {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		return false
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return 0
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return "0"
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return 0
	case protoreflect.StringKind:
		return ""
	case protoreflect.BytesKind:
		return ""
	case protoreflect.EnumKind:
		if fd.Enum() != nil && fd.Enum().Values().Len() > 0 {
			return string(fd.Enum().Values().Get(0).Name())
		}
		return 0
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return sampleMessageValue(fd.Message(), depth)
	default:
		return nil
	}
}

// MatchRule 检查指定 Host/Path 是否命中显式绑定规则或 Service 路径（供 WebSocket 二进制帧自动启用 PB 视图）。
func (r *ProtoRegistry) MatchRule(host, path string) (reqMsg, respMsg string, matchedReq, matchedResp bool) {
	if r == nil {
		return "", "", false, false
	}
	if md, by := r.ResolveMessage(host, path, "req", ""); md != nil && (by == "rule" || by == "service") {
		reqMsg = string(md.FullName())
		matchedReq = true
	}
	if md, by := r.ResolveMessage(host, path, "resp", ""); md != nil && (by == "rule" || by == "service") {
		respMsg = string(md.FullName())
		matchedResp = true
	}
	return reqMsg, respMsg, matchedReq, matchedResp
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

	cleanPath := strings.TrimSpace(path)
	if idx := strings.IndexByte(cleanPath, '?'); idx >= 0 {
		cleanPath = cleanPath[:idx]
	}
	if cleanPath != "" && !strings.HasPrefix(cleanPath, "/") {
		cleanPath = "/" + cleanPath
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
		if rule.PathPattern != "" && !protoWildcardMatch(strings.ToLower(rule.PathPattern), strings.ToLower(cleanPath)) {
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
	if md, ok := r.methods[cleanPath]; ok {
		if strings.EqualFold(side, "req") {
			return md.Input(), "service"
		}
		return md.Output(), "service"
	}
	for k, md := range r.methods {
		if strings.EqualFold(k, cleanPath) {
			if strings.EqualFold(side, "req") {
				return md.Input(), "service"
			}
			return md.Output(), "service"
		}
	}
	return nil, "wire"
}

// DecodePayload 对一段原始负载（gRPC / gRPC-Web / 裸 Protobuf）执行解帧、解压并套用 .proto Schema 解码。
// 命中 Schema 时跳过预解 Wire，避免双倍 CPU 解码与双份 JSON/Wire 字段膨胀。
func (r *ProtoRegistry) DecodePayload(raw []byte, contentType, grpcEncoding, host, path, side, explicitMsg string) (*GRPCDecoded, error) {
	md, matchedBy := r.ResolveMessage(host, path, side, explicitMsg)
	var resolver *protoregistry.Types
	if md != nil {
		resolver = r.protoJSONResolver()
	}

	if IsGRPCContentType(contentType) {
		res, err := DecodeGRPCFramesWithOptions(raw, contentType, grpcEncoding, md != nil)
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
				if jv, derr := decodeWithDescriptorResolver(fr.Payload, md, resolver); derr == nil {
					fr.MessageType = string(md.FullName())
					fr.SchemaMatched = true
					fr.JSON = jv
				} else {
					fr.Error = fmt.Sprintf("decode as %s failed: %v", md.FullName(), derr)
					if wv, werr := DecodeProtobufWire(fr.Payload, 0); werr == nil {
						fr.Wire = wv
					}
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
		if jv, err := decodeWithDescriptorResolver(raw, md, resolver); err == nil {
			fr.MessageType = string(md.FullName())
			fr.SchemaMatched = true
			fr.JSON = jv
		} else {
			fr.Error = fmt.Sprintf("按 %s 解码失败: %v", md.FullName(), err)
		}
	}
	if fr.JSON == nil {
		if wv, werr := DecodeProtobufWire(raw, 0); werr == nil {
			fr.Wire = wv
		} else if fr.Error == "" {
			fr.Error = fmt.Sprintf("wire format 解析失败: %v", werr)
		}
	}
	res.Frames = []GRPCFrame{fr}
	return res, nil
}

func decodeWithDescriptorResolver(payload []byte, md protoreflect.MessageDescriptor, resolver *protoregistry.Types) (any, error) {
	msg := dynamicpb.NewMessage(md)
	if err := proto.Unmarshal(payload, msg); err != nil {
		return nil, err
	}
	mOpts := protojson.MarshalOptions{
		UseProtoNames:   true,
		EmitUnpopulated: false,
	}
	if resolver != nil {
		mOpts.Resolver = resolver
	}
	jb, err := mOpts.Marshal(msg)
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
