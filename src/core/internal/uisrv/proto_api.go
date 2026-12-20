package uisrv

// Phase 3 A4/A5：.proto Schema 配置管理与 gRPC / gRPC-Web / Protobuf 结构化解码 API。
//
// 端点：
// - GET  /api/proto/config  返回 .proto 配置与当前编译状态（已加载文件数、Message/Method 列表、错误）
// - POST /api/proto/config  更新并重新编译 .proto，原子持久化到 proto_schemas.json
// - POST /api/proto/decode  对指定 Flow 的 req/resp 或任意 rawB64 负载执行 gRPC 解帧/解压 + .proto Schema 解码

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"qing/core/internal/atomicfile"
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

// loadProtoSchemas 在启动时从配置目录恢复 proto_schemas.json（不存在则跳过）。
func (a *Server) loadProtoSchemas() {
	if a.srv == nil {
		return
	}
	b, err := os.ReadFile(a.protoSchemaPath())
	if err != nil {
		return
	}
	var cfg proxy.ProtoSchemaConfig
	if err := json.Unmarshal(b, &cfg); err != nil {
		return
	}
	a.srv.ProtoRegistry().Load(cfg)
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
		if err := json.NewDecoder(io.LimitReader(r.Body, 4*1024*1024)).Decode(&cfg); err != nil {
			writeJSON(w, 400, map[string]string{"error": a.tReq(r, i18n.KeyCoreProtoJsonErr, "err", err)})
			return
		}
		st := reg.Load(cfg)
		if err := a.saveProtoSchemas(reg.Config()); err != nil {
			writeJSON(w, 500, map[string]string{"error": a.tReq(r, i18n.KeyCoreProtoSaveFail, "err", err)})
			return
		}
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
	ContentType  string `json:"contentType"`
	GRPCEncoding string `json:"grpcEncoding"`
	Host         string `json:"host"`
	Path         string `json:"path"`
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
	ct := strings.TrimSpace(req.ContentType)
	grpcEnc := strings.TrimSpace(req.GRPCEncoding)
	host := strings.TrimSpace(req.Host)
	path := strings.TrimSpace(req.Path)

	if req.RawB64 != "" {
		b, err := base64.StdEncoding.DecodeString(req.RawB64)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": a.tReq(r, i18n.KeyCoreProtoB64Fail, "err", err)})
			return
		}
		raw = b
	} else if req.FlowID != "" {
		var f *proxy.Flow
		bid := strings.TrimSpace(req.BatchID)
		if bid != "" && a.hist != nil {
			hf, err := a.hist.Flow(bid, req.FlowID)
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
			if bid != "" && a.hist != nil {
				raw = a.readHistoryFlowRawBytes(bid, f, "resp")
			} else {
				raw = a.readFlowRawBytes(f, "resp")
			}
		}
	}

	reg := a.srv.ProtoRegistry()
	decoded, err := reg.DecodePayload(raw, ct, grpcEnc, host, path, side, req.Message)
	st := reg.Status()
	if err != nil {
		writeJSON(w, 200, map[string]any{
			"ok":                false,
			"error":             err.Error(),
			"availableMessages": st.Messages,
		})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":                true,
		"isGrpc":            decoded.IsGRPC,
		"isGrpcWeb":         decoded.IsGRPCWeb,
		"isGrpcWebText":     decoded.IsGRPCWebText,
		"grpcEncoding":      decoded.GRPCEncoding,
		"frames":            decoded.Frames,
		"trailers":          decoded.Trailers,
		"matchedBy":         decoded.MatchedBy,
		"warning":           decoded.Warning,
		"availableMessages": st.Messages,
	})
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
