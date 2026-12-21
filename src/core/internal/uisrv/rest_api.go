package uisrv

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
	"qing/core/internal/rest"
)

type uisrvRestBridge struct {
	a *Server
}

func (b *uisrvRestBridge) ProxyAddr() string {
	b.a.cfgMu.Lock()
	ip := b.a.cfg.ListenIP
	port := b.a.cfg.Port
	b.a.cfgMu.Unlock()
	if ip == "" || ip == "0.0.0.0" {
		ip = "127.0.0.1"
	}
	if port <= 0 {
		port = 9000
	}
	return strings.TrimSpace(ip) + ":" + strconvItoa(port)
}

func (b *uisrvRestBridge) ProxyPort() int {
	b.a.cfgMu.Lock()
	p := b.a.cfg.Port
	b.a.cfgMu.Unlock()
	if p <= 0 {
		p = 9000
	}
	return p
}

func (b *uisrvRestBridge) IsCapturing() bool {
	if b.a.srv == nil {
		return false
	}
	return b.a.srv.Capturing()
}

func (b *uisrvRestBridge) CACertPEM() []byte {
	if b.a.srv == nil {
		return nil
	}
	p := b.a.srv.CACertPath()
	if p == "" {
		return nil
	}
	raw, _ := os.ReadFile(p)
	return raw
}

func (b *uisrvRestBridge) UpstreamProxyURL() string {
	if b.a.srv == nil {
		return ""
	}
	if !b.a.srv.UpstreamProxyEnabled() {
		return ""
	}
	return b.a.srv.UpstreamProxy()
}

func (b *uisrvRestBridge) ScriptEnv() proxy.ScriptEnv {
	if b.a.srv == nil {
		return proxy.ScriptEnv{}
	}
	return b.a.srv.ExtConfig().ScriptEnv
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func (a *Server) initREST() {
	dir := ""
	if a.configPath != "" {
		dir = filepath.Dir(a.configPath)
	} else {
		dir = os.TempDir()
	}
	a.restStore = rest.NewStore(dir)
	a.restClient = rest.NewClient(a.restStore, &uisrvRestBridge{a: a})
	a.wsClient = rest.NewWSManager(a.restStore, &uisrvRestBridge{a: a})
	// 环境变量展开挂在重放入口（而不是 REST 发送路径）：重放可能由 AI/MCP 直接发起，
	// 前端没有机会参与；只有内核注入才覆盖「按 id / 按 spec / 工具调用」全部路径。
	if a.srv != nil {
		a.srv.SetReplaySpecResolver(a.resolveReplayVars)
	}
}

func (a *Server) registerRESTRoutes() {
	a.mux.HandleFunc("/api/rest/send", a.handleRestSend)
	a.mux.HandleFunc("/api/rest/cancel", a.handleRestCancel)
	a.mux.HandleFunc("/api/rest/workspace", a.handleRestWorkspace)
	a.mux.HandleFunc("/api/rest/collections", a.handleRestCollections)
	a.mux.HandleFunc("/api/rest/collections/import", a.handleRestCollectionsImport)
	a.mux.HandleFunc("/api/rest/collections/export", a.handleRestCollectionsExport)
	a.mux.HandleFunc("/api/rest/collections/doc", a.handleRestCollectionsDoc)
	a.mux.HandleFunc("/api/rest/environments", a.handleRestEnvironments)
	a.mux.HandleFunc("/api/rest/environments/activate", a.handleRestEnvActivate)
	a.mux.HandleFunc("/api/rest/environments/builtins", a.handleRestEnvBuiltins)
	a.mux.HandleFunc("/api/rest/cookies", a.handleRestCookies)
	a.mux.HandleFunc("/api/rest/cookies/import", a.handleRestCookiesImport)
	a.mux.HandleFunc("/api/rest/history", a.handleRestHistory)
	a.mux.HandleFunc("/api/rest/history/settings", a.handleRestHistorySettings)
	a.mux.HandleFunc("/api/rest/curl/parse", a.handleRestCurlParse)
	a.mux.HandleFunc("/api/rest/curl/export", a.handleRestCurlExport)
	a.mux.HandleFunc("/api/rest/from-flow", a.handleRestFromFlow)
	a.registerWSClientRoutes()
}

func (a *Server) handleRestSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ReqID string       `json:"reqId"`
		API   rest.APIItem `json:"api"`
	}
	if !decodeJSONBody(w, r, 32<<20, &in) {
		return
	}
	// 防自环：拦掉打向本程序管理端口的请求
	vars := rest.EffectiveEnvMap(a.restStore.Environments())
	resolvedBase := rest.ResolveVars(in.API.URL.Base, vars, (&uisrvRestBridge{a: a}).ProxyPort())
	if u, err := url.Parse(strings.TrimSpace(resolvedBase)); err == nil {
		if msg := selfLoopReason(u, r.Host); msg != "" {
			writeJSON(w, 200, map[string]interface{}{"ok": false, "error": msg})
			return
		}
	}
	res := a.restClient.Send(r.Context(), in.ReqID, in.API)
	writeJSON(w, 200, map[string]interface{}{
		"ok":     res.Error == "",
		"result": res,
		"error":  res.Error,
	})
}

func (a *Server) handleRestCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ReqID string `json:"reqId"`
	}
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return
	}
	cancelled := a.restClient.Cancel(in.ReqID)
	writeJSON(w, 200, map[string]interface{}{"ok": true, "cancelled": cancelled})
}

func (a *Server) handleRestWorkspace(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, a.restStore.Workspace())
	case http.MethodPut:
		ws := rest.WorkspaceState{Defaults: rest.DefaultRequestSettings()}
		if !decodeJSONBody(w, r, 16<<20, &ws) {
			return
		}
		if err := a.restStore.SaveWorkspace(ws); err != nil {
			writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) handleRestCollections(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, map[string]interface{}{"collections": a.restStore.Collections()})
	case http.MethodPut:
		var in struct {
			Collections []*rest.CollectionNode `json:"collections"`
		}
		if !decodeJSONBody(w, r, 16<<20, &in) {
			return
		}
		if err := a.restStore.SaveCollections(in.Collections); err != nil {
			writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "collections": a.restStore.Collections()})
	case http.MethodPost:
		var node rest.CollectionNode
		if !decodeJSONBody(w, r, 8<<20, &node) {
			return
		}
		if err := a.restStore.UpsertCollection(&node); err != nil {
			writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "collections": a.restStore.Collections()})
	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			http.Error(w, "missing id", http.StatusBadRequest)
			return
		}
		if err := a.restStore.DeleteCollection(id); err != nil {
			writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "collections": a.restStore.Collections()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) handleRestCollectionsImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Format  string `json:"format"`
		Content string `json:"content"`
		Name    string `json:"name"`
	}
	if !decodeJSONBody(w, r, 16<<20, &in) {
		return
	}
	cols, envs, err := rest.ImportCollections(in.Format, in.Content, in.Name)
	if err != nil {
		writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	for _, c := range cols {
		if err := a.restStore.UpsertCollection(c); err != nil {
			writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
	}
	if len(envs) > 0 {
		cur := a.restStore.Environments()
		cur.Environments = append(cur.Environments, envs...)
		_ = a.restStore.SaveEnvironments(cur)
	}
	writeJSON(w, 200, map[string]interface{}{
		"ok":           true,
		"collections":  a.restStore.Collections(),
		"environments": a.restStore.Environments(),
		"importedCols": len(cols),
		"importedEnvs": len(envs),
	})
}

func (a *Server) handleRestCollectionsExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Format string `json:"format"` // qing|postman
		ID     string `json:"id"`
	}
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return
	}
	cols := a.restStore.Collections()
	if in.ID != "" {
		var filtered []*rest.CollectionNode
		for _, c := range cols {
			if c.ID == in.ID {
				filtered = append(filtered, c)
			}
		}
		cols = filtered
	}
	txt, err := rest.ExportCollectionJSON(in.Format, cols)
	if err != nil {
		writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	resp := map[string]interface{}{"ok": true, "content": txt}
	if strings.EqualFold(strings.TrimSpace(in.Format), "postman") {
		resp["skippedWs"] = rest.CountCollectionWSNodes(cols)
	}
	writeJSON(w, 200, resp)
}

func (a *Server) handleRestCollectionsDoc(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return
	}
	var target *rest.CollectionNode
	for _, c := range a.restStore.Collections() {
		if c.ID == in.ID {
			target = c
			break
		}
	}
	if target == nil {
		writeJSON(w, 404, map[string]interface{}{"ok": false, "error": a.tReq(r, i18n.KeyCoreRestCollNotFound)})
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "markdown": rest.ExportCollectionMarkdownLocale(target, a.RequestLocale(r))})
}

func (a *Server) handleRestEnvironments(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, a.restStore.Environments())
	case http.MethodPut:
		var in rest.EnvStoreData
		if !decodeJSONBody(w, r, 8<<20, &in) {
			return
		}
		if err := a.restStore.SaveEnvironments(in); err != nil {
			writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "data": a.restStore.Environments()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) handleRestEnvActivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return
	}
	if err := a.restStore.ActivateEnvironment(in.ID); err != nil {
		writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "data": a.restStore.Environments()})
}

func (a *Server) handleRestEnvBuiltins(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	port := (&uisrvRestBridge{a: a}).ProxyPort()
	writeJSON(w, 200, map[string]interface{}{
		"builtins": rest.BuiltinVarInfosLocale(port, a.RequestLocale(r)),
	})
}

func (a *Server) handleRestCookies(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, map[string]interface{}{"cookies": a.restStore.Cookies()})
	case http.MethodPut:
		var in struct {
			Cookies []rest.CookieEntry `json:"cookies"`
		}
		if !decodeJSONBody(w, r, 4<<20, &in) {
			return
		}
		if err := a.restStore.SaveCookies(in.Cookies); err != nil {
			writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "cookies": a.restStore.Cookies()})
	case http.MethodDelete:
		if err := a.restStore.SaveCookies([]rest.CookieEntry{}); err != nil {
			writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "cookies": []rest.CookieEntry{}})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) handleRestCookiesImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Text   string `json:"text"`
		Domain string `json:"domain"`
	}
	if !decodeJSONBody(w, r, 2<<20, &in) {
		return
	}
	parsed := rest.ParseBulkCookies(in.Text, in.Domain)
	cur := append(a.restStore.Cookies(), parsed...)
	if err := a.restStore.SaveCookies(cur); err != nil {
		writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "added": len(parsed), "cookies": a.restStore.Cookies()})
}

func (a *Server) handleRestHistory(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, map[string]interface{}{
			"history":     a.restStore.History(),
			"historyDays": a.restStore.Workspace().HistoryDays,
		})
	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if err := a.restStore.DeleteHistory(id); err != nil {
			writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "history": a.restStore.History()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) handleRestHistorySettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Days int `json:"days"`
	}
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return
	}
	if err := a.restStore.SetHistoryRetention(in.Days); err != nil {
		writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "historyDays": in.Days})
}

func (a *Server) handleRestCurlParse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Curl string `json:"curl"`
	}
	if !decodeJSONBody(w, r, 4<<20, &in) {
		return
	}
	api, err := rest.ParseCurl(in.Curl)
	if err != nil {
		writeJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "api": api})
}

func (a *Server) handleRestCurlExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		API     rest.APIItem           `json:"api"`
		Options rest.CurlExportOptions `json:"options"`
	}
	if !decodeJSONBody(w, r, 8<<20, &in) {
		return
	}
	vars := rest.EffectiveEnvMap(a.restStore.Environments())
	port := (&uisrvRestBridge{a: a}).ProxyPort()
	cmd := rest.ExportCurl(in.API, in.Options, vars, port)
	writeJSON(w, 200, map[string]interface{}{"ok": true, "curl": cmd})
}

// handleRestFromFlow 将已抓包会话（实时流或历史批次流）转换为完整的 APIItem（含落盘全文）。
func (a *Server) handleRestFromFlow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ID      string      `json:"id"`
		BatchID string      `json:"batchId"`
		Flow    *proxy.Flow `json:"flow"`
	}
	if !decodeJSONBody(w, r, 8<<20, &in) {
		return
	}
	var f *proxy.Flow
	var fullBody []byte

	if in.ID != "" && a.srv != nil {
		if lf := a.srv.FlowByID(in.ID); lf != nil {
			f = lf
			if a.srv.HasFullRequestBody(lf) {
				spec := a.srv.SpecFromFlowFull(lf)
				if spec.BodyB64 != "" {
					if rawB, err := base64.StdEncoding.DecodeString(spec.BodyB64); err == nil {
						fullBody = rawB
					}
				} else if spec.BodyFile != "" {
					if fp, err := os.Open(spec.BodyFile); err == nil {
						fullBody, _ = io.ReadAll(io.LimitReader(fp, 16<<20))
						_ = fp.Close()
					}
				} else if spec.Body != "" {
					fullBody = []byte(spec.Body)
				}
			}
		}
	}

	if f == nil && in.ID != "" && in.BatchID != "" && a.hist != nil {
		if hf, err := a.hist.Flow(in.BatchID, in.ID); err == nil && hf != nil {
			f = hf
			if p, ok := a.hist.ReqBodyPath(in.BatchID, in.ID); ok && p != "" {
				if fp, oerr := os.Open(p); oerr == nil {
					fullBody, _ = io.ReadAll(io.LimitReader(fp, 16<<20))
					_ = fp.Close()
				}
			}
		}
	}

	if f == nil {
		f = in.Flow
	}
	if f == nil {
		writeJSON(w, 404, map[string]interface{}{"ok": false, "error": a.tReq(r, i18n.KeyCoreRestFlowNotFound)})
		return
	}

	if f.IsWebSocket {
		wsCfg := rest.WSConfigFromFlow(f, a.restStore.Workspace().Defaults)
		writeJSON(w, 200, map[string]interface{}{"ok": true, "kind": "ws", "ws": wsCfg})
		return
	}

	api := rest.APIItemFromFlow(f, fullBody, a.restStore.Workspace().Defaults)
	writeJSON(w, 200, map[string]interface{}{"ok": true, "kind": "api", "api": api})
}
