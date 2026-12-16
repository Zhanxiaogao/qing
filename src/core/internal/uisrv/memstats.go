package uisrv

import (
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
)

var (
	memProvidersMu sync.RWMutex
	memProviders   = map[string]func() map[string]any{}
)

// RegisterMemStatsProvider 注册额外的只读内存诊断指标提供者（如桌面壳窗口/句柄计数）。
// 保持 uisrv 不反向依赖 cmd/desktop。
func RegisterMemStatsProvider(name string, fn func() map[string]any) {
	if name == "" || fn == nil {
		return
	}
	memProvidersMu.Lock()
	memProviders[name] = fn
	memProvidersMu.Unlock()
}

func collectMemProviders() map[string]any {
	memProvidersMu.RLock()
	if len(memProviders) == 0 {
		memProvidersMu.RUnlock()
		return nil
	}
	snap := make(map[string]func() map[string]any, len(memProviders))
	for k, fn := range memProviders {
		snap[k] = fn
	}
	memProvidersMu.RUnlock()

	out := make(map[string]any, len(snap))
	for k, fn := range snap {
		if m := fn(); m != nil {
			out[k] = m
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// handleDebugMemStats 输出当前进程的 Go 运行时内存、抓包内核驻留计数及扩展诊断指标。
//
// GET /api/debug/memstats 只读采样
// GET /api/debug/memstats?gc=1 先触发一次 GC + debug.FreeOSMemory 再采样
func (a *Server) handleDebugMemStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false})
		return
	}
	if r.URL.Query().Get("gc") == "1" {
		runtime.GC()
		debug.FreeOSMemory()
	}

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	a.aiMu.Lock()
	convs := make([]*aiConv, 0, len(a.aiConvs))
	for _, c := range a.aiConvs {
		if c != nil {
			convs = append(convs, c)
		}
	}
	a.aiMu.Unlock()

	aiConvMsgs := 0
	for _, c := range convs {
		c.mu.Lock()
		aiConvMsgs += len(c.messages)
		c.mu.Unlock()
	}

	resp := map[string]any{
		"ok":       true,
		"pid":      os.Getpid(),
		"uptimeMs": time.Since(jankStart).Milliseconds(),
		"runtime": map[string]any{
			"heapAlloc":    ms.HeapAlloc,
			"heapInuse":    ms.HeapInuse,
			"heapIdle":     ms.HeapIdle,
			"heapReleased": ms.HeapReleased,
			"heapSys":      ms.HeapSys,
			"heapObjects":  ms.HeapObjects,
			"stackInuse":   ms.StackInuse,
			"sys":          ms.Sys,
			"numGC":        ms.NumGC,
			"numGoroutine": runtime.NumGoroutine(),
			"goMemLimit":   debug.SetMemoryLimit(-1),
		},
		"proxy": a.srv.MemStats(),
		"uisrv": map[string]any{
			"aiConvs":        len(convs),
			"aiConvMessages": aiConvMsgs,
		},
	}
	if extra := collectMemProviders(); len(extra) > 0 {
		resp["extra"] = extra
	}
	writeJSON(w, http.StatusOK, resp)
}
