package uisrv

// gRPC 调试客户端 HTTP & SSE API。
// 端点：
//   POST /api/grpc/session/start
//   POST /api/grpc/session/send
//   POST /api/grpc/session/halfclose
//   POST /api/grpc/session/cancel
//   POST /api/grpc/session/close
//   GET  /api/grpc/session/state?sessionId=...
//   GET  /api/grpc/session/stream?sessionId=...
//   GET|POST|DELETE /api/grpc/history
//   GET|POST|DELETE /api/grpc/presets

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"qing/core/internal/grpcclient"
	"qing/core/internal/rest"
)

func (a *Server) localProxyPort() int {
	a.cfgMu.Lock()
	port := a.cfg.Port
	a.cfgMu.Unlock()
	if port <= 0 {
		port = 8888
	}
	return port
}

func (a *Server) localProxyAddr() string {
	return "127.0.0.1:" + strconv.Itoa(a.localProxyPort())
}

func (a *Server) effectiveEnvVars() (map[string]string, int) {
	port := a.localProxyPort()
	if a.restStore == nil {
		return nil, port
	}
	return rest.EffectiveEnvMap(a.restStore.Environments()), port
}

func (a *Server) expandGRPCTransport(tr *grpcclient.TransportOptions) {
	if tr == nil {
		return
	}
	vars, port := a.effectiveEnvVars()
	tr.Target = rest.ResolveVars(tr.Target, vars, port)
	tr.CACertPath = rest.ResolveVars(tr.CACertPath, vars, port)
	tr.ClientCertPath = rest.ResolveVars(tr.ClientCertPath, vars, port)
	tr.ClientKeyPath = rest.ResolveVars(tr.ClientKeyPath, vars, port)
	if len(tr.Metadata) > 0 {
		expanded := make([][2]string, len(tr.Metadata))
		for i, kv := range tr.Metadata {
			expanded[i] = [2]string{
				rest.ResolveVars(kv[0], vars, port),
				rest.ResolveVars(kv[1], vars, port),
			}
		}
		tr.Metadata = expanded
	}
	if tr.Auth != nil {
		ac := *tr.Auth
		ac.Token = rest.ResolveVars(ac.Token, vars, port)
		ac.Username = rest.ResolveVars(ac.Username, vars, port)
		ac.Password = rest.ResolveVars(ac.Password, vars, port)
		ac.Key = rest.ResolveVars(ac.Key, vars, port)
		ac.Value = rest.ResolveVars(ac.Value, vars, port)
		tr.Auth = &ac
	}
}

func (a *Server) initGRPC() {
	if a.srv == nil {
		return
	}
	p := a.configPath
	if p == "" {
		p = chooseConfigPath(a.certMgr)
	}
	dir := filepath.Dir(p)
	if dir == "" || dir == "." {
		dir = "."
	}
	a.grpcStore = grpcclient.NewStore(dir)
	a.grpcMgr = grpcclient.NewSessionManager(a.srv.ProtoRegistry())
	a.grpcMgr.SetOnFinish(func(snap grpcclient.SessionSnapshot, req grpcclient.StartRequest) {
		if a.grpcStore == nil {
			return
		}
		_ = a.grpcStore.AddHistory(grpcclient.HistoryItem{
			Target:         snap.Target,
			FullPath:       snap.FullPath,
			CallType:       snap.CallType,
			Protocol:       snap.Protocol,
			PayloadMode:    snap.PayloadMode,
			Payload:        req.Payload,
			ReqMessage:     req.ReqMessage,
			RespMessage:    req.RespMessage,
			Transport:      req.Transport,
			Status:         snap.Status,
			GRPCStatus:     snap.GRPCStatus,
			GRPCStatusName: snap.GRPCStatusName,
			ElapsedMs:      snap.ElapsedMs,
			MsgCount:       len(snap.Messages),
			Error:          snap.Error,
		})
	})
	a.loadProtoSchemasAndReflectionAsync()
}

func (a *Server) registerGRPCRoutes() {
	a.mux.HandleFunc("/api/proto/encode", a.handleProtoEncode)
	a.mux.HandleFunc("/api/proto/tree", a.handleProtoTree)
	a.mux.HandleFunc("/api/proto/sample", a.handleProtoSample)
	a.mux.HandleFunc("/api/proto/match", a.handleProtoMatch)
	a.mux.HandleFunc("/api/proto/reflection", a.handleProtoReflection)
	a.mux.HandleFunc("/api/proto/reflection/fetch", a.handleProtoReflectionFetch)
	a.mux.HandleFunc("/api/proto/reflection/delete", a.handleProtoReflectionDelete)

	a.mux.HandleFunc("/api/grpc/session/start", a.handleGRPCSessionStart)
	a.mux.HandleFunc("/api/grpc/session/send", a.handleGRPCSessionSend)
	a.mux.HandleFunc("/api/grpc/session/halfclose", a.handleGRPCSessionHalfClose)
	a.mux.HandleFunc("/api/grpc/session/cancel", a.handleGRPCSessionCancel)
	a.mux.HandleFunc("/api/grpc/session/clear", a.handleGRPCSessionClear)
	a.mux.HandleFunc("/api/grpc/session/close", a.handleGRPCSessionClose)
	a.mux.HandleFunc("/api/grpc/session/state", a.handleGRPCSessionState)
	a.mux.HandleFunc("/api/grpc/session/stream", a.handleGRPCSessionStream)
	a.mux.HandleFunc("/api/grpc/history", a.handleGRPCHistory)
	a.mux.HandleFunc("/api/grpc/presets", a.handleGRPCPresets)
}

func (a *Server) handleGRPCSessionStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req grpcclient.StartRequest
	if !decodeJSONBody(w, r, 16<<20, &req) {
		return
	}
	vars, port := a.effectiveEnvVars()
	req.FullPath = rest.ResolveVars(req.FullPath, vars, port)
	if req.PayloadMode == "" || strings.EqualFold(req.PayloadMode, "json") {
		req.Payload = rest.ResolveVars(req.Payload, vars, port)
	}
	a.expandGRPCTransport(&req.Transport)
	scheme, hostPort, err := grpcclient.NormalizeTarget(req.Transport.Target, req.Transport.Protocol, req.Transport.UseTLSForWeb)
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
	if req.Transport.UseLocalProxy && strings.TrimSpace(req.Transport.LocalProxyAddr) == "" {
		req.Transport.LocalProxyAddr = a.localProxyAddr()
	}
	snap, err := a.grpcMgr.Start(req)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "state": snap})
}

func (a *Server) handleGRPCSessionSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req grpcclient.SendRequest
	if !decodeJSONBody(w, r, 16<<20, &req) {
		return
	}
	if req.PayloadMode == "" || strings.EqualFold(req.PayloadMode, "json") {
		vars, port := a.effectiveEnvVars()
		req.Payload = rest.ResolveVars(req.Payload, vars, port)
	}
	msg, err := a.grpcMgr.Send(req)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": msg})
}

func (a *Server) handleGRPCSessionHalfClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	snap := a.grpcMgr.HalfClose(req.SessionID)
	writeJSON(w, 200, map[string]any{"ok": true, "state": snap})
}

func (a *Server) handleGRPCSessionCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	snap := a.grpcMgr.Cancel(req.SessionID)
	writeJSON(w, 200, map[string]any{"ok": true, "state": snap})
}

func (a *Server) handleGRPCSessionClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	snap := a.grpcMgr.ClearMessages(req.SessionID)
	writeJSON(w, 200, map[string]any{"ok": true, "state": snap})
}

func (a *Server) handleGRPCSessionClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	a.grpcMgr.CloseSession(req.SessionID)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *Server) handleGRPCSessionState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sid := strings.TrimSpace(r.URL.Query().Get("sessionId"))
	if sid == "" {
		http.Error(w, "missing sessionId", http.StatusBadRequest)
		return
	}
	includeMsgs := r.URL.Query().Get("messages") != "0"
	writeJSON(w, 200, map[string]any{"ok": true, "state": a.grpcMgr.State(sid, includeMsgs)})
}

func (a *Server) handleGRPCSessionStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sid := strings.TrimSpace(r.URL.Query().Get("sessionId"))
	if sid == "" {
		http.Error(w, "missing sessionId", http.StatusBadRequest)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	snap, ch, unsub := a.grpcMgr.Subscribe(sid)
	defer unsub()

	rc := http.NewResponseController(w)
	writeSSE := func(evName string, v any) bool {
		b, err := json.Marshal(v)
		if err != nil {
			return false
		}
		_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := w.Write([]byte("event: " + evName + "\ndata: " + string(b) + "\n\n")); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !writeSSE("snapshot", snap) {
		return
	}

	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			if dropped := a.grpcMgr.DrainSubDropped(sid, ch); dropped > 0 {
				if !writeSSE("dropped", map[string]any{"count": dropped}) {
					return
				}
			}
			_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := w.Write([]byte(": ping\n\n")); err != nil {
				return
			}
			flusher.Flush()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if dropped := a.grpcMgr.DrainSubDropped(sid, ch); dropped > 0 {
				if !writeSSE("dropped", map[string]any{"count": dropped}) {
					return
				}
			}
			switch ev.Type {
			case "state":
				if !writeSSE("state", ev.State) {
					return
				}
			case "headers":
				if !writeSSE("headers", ev.Headers) {
					return
				}
			case "trailers":
				if !writeSSE("trailers", ev.Trailers) {
					return
				}
			case "message":
				if !writeSSE("message", ev.Message) {
					return
				}
			case "cleared":
				if !writeSSE("cleared", ev.State) {
					return
				}
			}
		}
	}
}

func (a *Server) handleGRPCHistory(w http.ResponseWriter, r *http.Request) {
	if a.grpcStore == nil {
		writeJSON(w, 200, map[string]any{"ok": true, "items": []any{}})
		return
	}
	switch r.Method {
	case http.MethodGet:
		if id := strings.TrimSpace(r.URL.Query().Get("id")); id != "" {
			item, ok := a.grpcStore.GetHistory(id)
			if !ok {
				writeJSON(w, 404, map[string]any{"ok": false, "error": "history item not found"})
				return
			}
			writeJSON(w, 200, map[string]any{"ok": true, "item": item})
			return
		}
		if r.URL.Query().Get("full") == "1" {
			writeJSON(w, 200, map[string]any{"ok": true, "items": a.grpcStore.ListHistory()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "items": a.grpcStore.ListHistorySummaries()})
	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			var req struct {
				ID string `json:"id"`
			}
			if r.Body != nil {
				_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
				id = strings.TrimSpace(req.ID)
			}
		}
		if err := a.grpcStore.DeleteHistory(id); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "items": a.grpcStore.ListHistorySummaries()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) handleGRPCPresets(w http.ResponseWriter, r *http.Request) {
	if a.grpcStore == nil {
		writeJSON(w, 200, map[string]any{"ok": true, "items": []any{}})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, map[string]any{"ok": true, "items": a.grpcStore.ListPresets()})
	case http.MethodPost:
		var item grpcclient.PresetItem
		if !decodeJSONBody(w, r, 4<<20, &item) {
			return
		}
		saved, err := a.grpcStore.SavePreset(item)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "item": saved, "items": a.grpcStore.ListPresets()})
	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			var req struct {
				ID string `json:"id"`
			}
			if r.Body != nil {
				_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
				id = strings.TrimSpace(req.ID)
			}
		}
		if err := a.grpcStore.DeletePreset(id); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "items": a.grpcStore.ListPresets()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
