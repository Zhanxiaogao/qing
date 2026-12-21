package uisrv

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"qing/core/internal/rest"
)

func (a *Server) registerWSClientRoutes() {
	a.mux.HandleFunc("/api/rest/ws/connect", a.handleRestWSConnect)
	a.mux.HandleFunc("/api/rest/ws/disconnect", a.handleRestWSDisconnect)
	a.mux.HandleFunc("/api/rest/ws/send", a.handleRestWSSend)
	a.mux.HandleFunc("/api/rest/ws/stream", a.handleRestWSStream)
	a.mux.HandleFunc("/api/rest/ws/message", a.handleRestWSMessage)
	a.mux.HandleFunc("/api/rest/ws/state", a.handleRestWSState)
	a.mux.HandleFunc("/api/rest/ws/clear", a.handleRestWSClear)
}

func (a *Server) handleRestWSConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		TabKey string        `json:"tabKey"`
		WS     rest.WSConfig `json:"ws"`
	}
	if !decodeJSONBody(w, r, 8<<20, &in) {
		return
	}
	// 防自环：展开变量并将 ws/wss 临时映射为 http/https 后复用 selfLoopReason 拦掉管理端口
	vars := rest.EffectiveEnvMap(a.restStore.Environments())
	resolvedBase := strings.TrimSpace(rest.ResolveVars(in.WS.URL.Base, vars, (&uisrvRestBridge{a: a}).ProxyPort()))
	checkURL := resolvedBase
	if low := strings.ToLower(checkURL); strings.HasPrefix(low, "ws://") {
		checkURL = "http://" + checkURL[len("ws://"):]
	} else if strings.HasPrefix(low, "wss://") {
		checkURL = "https://" + checkURL[len("wss://"):]
	}
	if u, err := url.Parse(checkURL); err == nil {
		if msg := selfLoopReason(u, r.Host); msg != "" {
			writeJSON(w, 200, map[string]interface{}{"ok": false, "error": msg})
			return
		}
	}

	state, err := a.wsClient.Connect(in.TabKey, in.WS)
	if err != nil {
		writeJSON(w, 200, map[string]interface{}{"ok": false, "error": err.Error(), "state": state})
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "state": state})
}

func (a *Server) handleRestWSDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		TabKey string `json:"tabKey"`
		Code   int    `json:"code"`
		Reason string `json:"reason"`
	}
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return
	}
	state := a.wsClient.Disconnect(in.TabKey, in.Code, in.Reason)
	writeJSON(w, 200, map[string]interface{}{"ok": true, "state": state})
}

func (a *Server) handleRestWSSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in rest.WSSendRequest
	if !decodeJSONBody(w, r, 16<<20, &in) {
		return
	}
	msg, err := a.wsClient.Send(in)
	if err != nil {
		writeJSON(w, 200, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "message": msg})
}

func (a *Server) handleRestWSState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tabKey := strings.TrimSpace(r.URL.Query().Get("tabKey"))
	if tabKey == "" {
		http.Error(w, "missing tabKey", http.StatusBadRequest)
		return
	}
	includeMsgs := r.URL.Query().Get("messages") != "0"
	writeJSON(w, 200, map[string]interface{}{"ok": true, "state": a.wsClient.State(tabKey, includeMsgs)})
}

func (a *Server) handleRestWSMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tabKey := strings.TrimSpace(r.URL.Query().Get("tabKey"))
	seqStr := strings.TrimSpace(r.URL.Query().Get("seq"))
	seq, err := strconv.Atoi(seqStr)
	if tabKey == "" || err != nil {
		http.Error(w, "invalid tabKey or seq", http.StatusBadRequest)
		return
	}
	msg, ok := a.wsClient.GetMessage(tabKey, seq)
	if !ok {
		writeJSON(w, 404, map[string]interface{}{"ok": false, "error": "message not found"})
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "message": msg})
}

func (a *Server) handleRestWSClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		TabKey string `json:"tabKey"`
	}
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return
	}
	a.wsClient.ClearMessages(in.TabKey)
	writeJSON(w, 200, map[string]interface{}{"ok": true})
}

func (a *Server) handleRestWSStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tabKey := strings.TrimSpace(r.URL.Query().Get("tabKey"))
	if tabKey == "" {
		http.Error(w, "missing tabKey", http.StatusBadRequest)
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

	snap, ch, unsub := a.wsClient.Subscribe(tabKey)
	defer unsub()

	writeSSE := func(evName string, v interface{}) bool {
		b, err := json.Marshal(v)
		if err != nil {
			return false
		}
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
			if _, err := w.Write([]byte(": ping\n\n")); err != nil {
				return
			}
			flusher.Flush()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			switch ev.Type {
			case "state":
				if !writeSSE("state", ev.State) {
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
