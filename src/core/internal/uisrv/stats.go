package uisrv

// A23 流量统计报表。
//
// 为什么需要它：会话列表是**逐条**视图，工作台是**筛选**视图 —— 两者都回答不了
// 「这一轮抓下来，谁最占带宽」「哪个域名请求最多」「有多少条 4xx/5xx」这类问题。
// 抓完一轮要看结论，得自己在几万行里翻，或者把 HAR 导出去用别的工具算。
//
// 本文件只做一件事：把**当前已捕获的会话**按某个维度聚合成一张报表
// （条数 / 请求字节 / 响应字节 / 总字节 / 耗时 / 异常），并按指定口径排序。
// 导出留给前端 —— 数据本来就在响应里，前端拼 CSV 比后端再写一遍序列化更省事，
// 也避免「导出接口」和「查询接口」两处口径各写一遍、日后改一处漏一处。
//
// 口径说明（容易被问到的几处）：
// - 体积一律用 Flow 上的 ReqSize / RespSize（后端在转发时算好的**解码前**总量，
// 含头与体），不是 body 长度 —— 否则「一条大响应头」会被算成 0。
// - 只统计**当前缓冲里**的会话（受 maxFlows 上限约束；maxFlows=0 表示不限制）。清空列表后报表归零，
// 这是刻意的：报表说的是「现在手里的这些流量」。
// - 聚合对象是 `Flows` 返回的**摘要副本** —— 拿不到头/正文（用不上），
// 但因为是副本，读的时候不会和转发 goroutine 抢同一块内存。

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"qing/core/internal/proxy"
)

// StatsGroup 是一个分组（一个域名 / 一个应用 / 一种状态码…）的汇总。
type StatsGroup struct {
	Key        string `json:"key"`
	Count      int    `json:"count"`
	ReqBytes   int64  `json:"reqBytes"`
	RespBytes  int64  `json:"respBytes"`
	TotalBytes int64  `json:"totalBytes"`
	TotalMs    int64  `json:"totalMs"`
	AvgMs      int64  `json:"avgMs"`
	MaxMs      int64  `json:"maxMs"`
	Errors     int    `json:"errors"` // Error 非空（转发真的失败）
	Bad        int    `json:"bad"`    // 状态码 >= 400
}

// StatsReport 是一次统计请求的完整结果。
type StatsReport struct {
	By         string       `json:"by"`
	Sort       string       `json:"sort"`
	TotalFlows int          `json:"totalFlows"`
	ReqBytes   int64        `json:"reqBytes"`
	RespBytes  int64        `json:"respBytes"`
	TotalBytes int64        `json:"totalBytes"`
	TotalMs    int64        `json:"totalMs"`
	Errors     int          `json:"errors"`
	Bad        int          `json:"bad"`
	GroupTotal int          `json:"groupTotal"` // 聚合出的分组总数（截断前）
	Rows       []StatsGroup `json:"rows"`       // 已排序 + 已截断
	Truncated  bool         `json:"truncated"`  // rows 是否被 top 截断
	StartedMs  int64        `json:"startedMs"`  // 最早一条会话的开始时间
	EndedMs    int64        `json:"endedMs"`    // 最晚一条会话的结束时间
	DurationMs int64        `json:"durationMs"` // 抓包窗口长度（EndedMs - StartedMs）
	HostCount  int          `json:"hostCount"`  // 去重域名数（与 rows 同口径：只算通过 keyword 过滤的会话）
}

// statsMaxTop 是 rows 的硬上限，防「一次要全部十万行」把响应撑爆。
const statsMaxTop = 500

// statsDims 是允许的分组维度 —— 白名单，未知值一律回落到 host。
var statsDims = map[string]bool{
	"host": true, "app": true, "device": true,
	"method": true, "status": true, "proto": true, "mime": true,
}

// statsSorts 是允许的排序口径。
var statsSorts = map[string]bool{
	"size":   true, // 总字节降序（默认）
	"count":  true, // 条数降序
	"name":   true, // 键名升序
	"errors": true, // 异常数降序
	"avg":    true, // 平均耗时降序
}

// statsKeyBy 按维度取出某个会话的分组键。
func statsKeyBy(f *proxy.Flow, by string) string {
	switch by {
	case "app":
		if s := strings.TrimSpace(f.AppName); s != "" {
			return s
		}
		return "(未知应用)" // i18n-ignore: stats sentinel
	case "device":
		if s := strings.TrimSpace(f.DeviceName); s != "" {
			return s
		}
		return "(未知设备)" // i18n-ignore: stats sentinel
	case "method":
		if s := strings.TrimSpace(f.Method); s != "" {
			return strings.ToUpper(s)
		}
		return "(未知方法)" // i18n-ignore: stats sentinel
	case "status":
		if f.StatusCode == 0 {
			return "(无响应)" // i18n-ignore: stats sentinel
		}
		return strconv.Itoa(f.StatusCode)
	case "proto":
		if s := strings.TrimSpace(f.Protocol); s != "" {
			return s
		}
		return "(未知协议)" // i18n-ignore: stats sentinel
	case "mime":
		return statsMimeKey(f.RespContentType)
	default: // host
		return statsHostKey(f.Host)
	}
}

// statsHostKey 把 Host 归一成「小写域名」（去掉端口与 IPv6 方括号）。
//
// 为什么必须去端口：**两条转发路径记下来的 Host 形状不一样** ——
// 抓包路径记的是 `r.Host` 原文（`example.com:8443`），重发路径记的是 URL 的 Host
// 乃至纯域名。不归一的后果是同一个站点在报表里被拆成两组
// （`192.168.137.1:19444` 与 `192.168.137.1`），用户会以为"抓漏了"。
// 「按域名」就该是域名 —— 端口差异在这个维度上没有意义。
func statsHostKey(host string) string {
	h := strings.TrimSpace(host)
	if h == "" {
		return "(无主机)" // i18n-ignore: stats sentinel
	}
	if strings.HasPrefix(h, "[") {
		// IPv6 字面量：[::1]:443 → ::1
		if i := strings.Index(h, "]"); i >= 0 {
			h = h[1:i]
		}
	} else if i := strings.LastIndex(h, ":"); i >= 0 && strings.Count(h, ":") == 1 {
		// 只有一个冒号 → 是 host:port；多个冒号说明是没带方括号的 IPv6，原样保留
		h = h[:i]
	}
	h = strings.ToLower(strings.Trim(h, "[]"))
	if h == "" {
		return "(无主机)" // i18n-ignore: stats sentinel
	}
	return h
}

// statsMimeKey 把 Content-Type 归一成「类型/子类型」（去掉 charset 等参数与大小写差异）。
// 空值统一归到 "(无响应类型)"，否则会凭空多出一个叫 "" 的分组。
func statsMimeKey(ct string) string {
	s := strings.TrimSpace(ct)
	if s == "" {
		return "(无响应类型)" // i18n-ignore: stats sentinel
	}
	if i := strings.Index(s, ";"); i >= 0 {
		s = s[:i]
	}
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "(无响应类型)" // i18n-ignore: stats sentinel
	}
	return s
}

// handleStats 是 /api/stats 的实现。
//
// GET /api/stats?by=host&sort=size&top=50
//
// 全部参数都有默认值，裸调 `/api/stats` 即得「按域名、按体积降序、全部行」。
func (a *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	by := strings.ToLower(strings.TrimSpace(q.Get("by")))
	if !statsDims[by] {
		by = "host"
	}
	order := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if !statsSorts[order] {
		order = "size"
	}
	top := 0
	if v := q.Get("top"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			top = n
		}
	}
	if top > statsMaxTop {
		top = statsMaxTop
	}
	// keyword：在**分组键**上做子串过滤（不区分大小写）。用来回答
	// 「只看 api.example.com 这一族」这类问题，而不必把整张表拉下来自己筛。
	kw := strings.ToLower(strings.TrimSpace(q.Get("keyword")))

	writeJSON(w, 200, buildStatsReport(a.srv.Flows(), by, order, top, kw))
}

// buildStatsReport 是统计的**纯函数**核心：给定会话列表与口径，算出报表。
//
// 之所以把 handler 拆成一个「纯计算 + 一个薄薄的取参加写响应」，是为了让口径本身
// 可以被单测直接钉住 —— 通过 HTTP 造「带体积、带状态码、带异常」的会话在同一个进程里
// 很别扭（会话是抓包过程产生的），而聚合口径恰恰是这份报表最容易算错的地方。
func buildStatsReport(flows []*proxy.Flow, by, order string, top int, kw string) StatsReport {
	rep := StatsReport{By: by, Sort: order, Rows: []StatsGroup{}}
	// kw 在这里再归一化一次：handler 已经归一过，但纯函数不该假设调用方一定守规矩
	kw = strings.ToLower(strings.TrimSpace(kw))

	idx := make(map[string]int, 64)
	hosts := make(map[string]struct{}, 64)
	var firstMs, lastMs int64

	for _, f := range flows {
		if f == nil {
			continue
		}
		// 跳过「进行中」的会话 —— 它还没有状态码/大小/时长，
		// 计进任何分组都会把口径弄脏（例如凭空多出一批「无状态码」请求）。
		if f.Pending {
			continue
		}
		// 时间窗口：用请求开始时间与响应结束时间夹出一个区间
		if f.ReqStartMs > 0 && (firstMs == 0 || f.ReqStartMs < firstMs) {
			firstMs = f.ReqStartMs
		}
		if f.RespEndMs > 0 && f.RespEndMs > lastMs {
			lastMs = f.RespEndMs
		}

		key := statsKeyBy(f, by)
		if kw != "" && !strings.Contains(strings.ToLower(key), kw) {
			continue
		}
		// hostCount 只统计**通过过滤**的会话 —— 它和总计、表格是同一套口径。
		// 早先写成全量去重，结果过滤后摘要显示「共 1 条 … 域名 2 个」，
		// 表里只有一行，自相矛盾（用户在界面上看得到这个不一致）。
		if h := statsHostKey(f.Host); h != "" && h != "(无主机)" { // i18n-ignore: stats sentinel
			hosts[h] = struct{}{}
		}
		rep.TotalFlows++
		rep.ReqBytes += int64(f.ReqSize)
		rep.RespBytes += int64(f.RespSize)
		rep.TotalMs += f.DurationMs
		if f.Error != "" {
			rep.Errors++
		}
		if f.StatusCode >= 400 {
			rep.Bad++
		}

		gi, ok := idx[key]
		if !ok {
			gi = len(rep.Rows)
			idx[key] = gi
			rep.Rows = append(rep.Rows, StatsGroup{Key: key})
		}
		g := &rep.Rows[gi]
		g.Count++
		g.ReqBytes += int64(f.ReqSize)
		g.RespBytes += int64(f.RespSize)
		g.TotalMs += f.DurationMs
		if f.DurationMs > g.MaxMs {
			g.MaxMs = f.DurationMs
		}
		if f.Error != "" {
			g.Errors++
		}
		if f.StatusCode >= 400 {
			g.Bad++
		}
	}

	// 派生字段：总字节 / 平均耗时（在排序前一次性算好，避免比较函数里重算）
	for i := range rep.Rows {
		g := &rep.Rows[i]
		g.TotalBytes = g.ReqBytes + g.RespBytes
		if g.Count > 0 {
			g.AvgMs = g.TotalMs / int64(g.Count)
		}
	}
	rep.TotalBytes = rep.ReqBytes + rep.RespBytes
	rep.GroupTotal = len(rep.Rows)
	rep.HostCount = len(hosts)
	rep.StartedMs, rep.EndedMs = firstMs, lastMs
	if lastMs > firstMs {
		rep.DurationMs = lastMs - firstMs
	}

	// 排序：**必须稳定**且带次级键 —— 体积相同的域名若顺序随机，
	// 用户每次刷新看到的表都在跳，会以为数据在变。
	switch order {
	case "count":
		sort.SliceStable(rep.Rows, func(i, j int) bool {
			if rep.Rows[i].Count != rep.Rows[j].Count {
				return rep.Rows[i].Count > rep.Rows[j].Count
			}
			return rep.Rows[i].Key < rep.Rows[j].Key
		})
	case "name":
		sort.SliceStable(rep.Rows, func(i, j int) bool { return rep.Rows[i].Key < rep.Rows[j].Key })
	case "errors":
		sort.SliceStable(rep.Rows, func(i, j int) bool {
			a, b := rep.Rows[i], rep.Rows[j]
			if a.Errors+a.Bad != b.Errors+b.Bad {
				return a.Errors+a.Bad > b.Errors+b.Bad
			}
			return a.Key < b.Key
		})
	case "avg":
		sort.SliceStable(rep.Rows, func(i, j int) bool {
			if rep.Rows[i].AvgMs != rep.Rows[j].AvgMs {
				return rep.Rows[i].AvgMs > rep.Rows[j].AvgMs
			}
			return rep.Rows[i].Key < rep.Rows[j].Key
		})
	default: // size
		sort.SliceStable(rep.Rows, func(i, j int) bool {
			if rep.Rows[i].TotalBytes != rep.Rows[j].TotalBytes {
				return rep.Rows[i].TotalBytes > rep.Rows[j].TotalBytes
			}
			return rep.Rows[i].Key < rep.Rows[j].Key
		})
	}

	if top > 0 && len(rep.Rows) > top {
		rep.Rows = rep.Rows[:top]
		rep.Truncated = true
	}
	return rep
}
