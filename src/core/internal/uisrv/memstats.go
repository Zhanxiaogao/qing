package uisrv

import (
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultGoMemLimitBytes int64 = 512 << 20 // 512 MiB

// ApplyDefaultMemLimit 在进程启动早期设置 Go 软内存上限，避免长跑场景下默认 GOGC=100 导致堆持续膨胀。
// 若进程已显式设置 GOMEMLIMIT 环境变量，则尊重外部配置不覆盖；支持 QING_GOMEMLIMIT（如 768 / 768MiB / 0）微调。
func ApplyDefaultMemLimit() int64 {
	if strings.TrimSpace(os.Getenv("GOMEMLIMIT")) != "" {
		return debug.SetMemoryLimit(-1)
	}
	limit := defaultGoMemLimitBytes
	if raw := strings.TrimSpace(os.Getenv("QING_GOMEMLIMIT")); raw != "" {
		switch strings.ToLower(raw) {
		case "0", "off", "none", "disable":
			return debug.SetMemoryLimit(-1)
		default:
			if v, ok := parseMemLimitEnv(raw); ok && v > 0 {
				limit = v
			}
		}
	}
	return debug.SetMemoryLimit(limit)
}

func parseMemLimitEnv(raw string) (int64, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	mult := int64(1 << 20) // 纯数字默认按 MiB 解析
	for _, suf := range []struct {
		unit string
		m    int64
	}{
		{"gib", 1 << 30},
		{"gb", 1 << 30},
		{"g", 1 << 30},
		{"mib", 1 << 20},
		{"mb", 1 << 20},
		{"m", 1 << 20},
		{"b", 1},
	} {
		if strings.HasSuffix(s, suf.unit) {
			s = strings.TrimSpace(strings.TrimSuffix(s, suf.unit))
			mult = suf.m
			break
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n * mult, true
}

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
