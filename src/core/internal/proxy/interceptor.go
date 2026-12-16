package proxy

// 拦截器命中明细。
//
// 背景：原来的 Flow.Interceptors 只是一个**去重的类别集合**
// （gate / rewrite / mapLocal / breakpoint / mirror / script，见 proxy.go 的 addInterceptor），
// 它回答的是「这条会话被哪几**类**拦截器碰过」，够用来画列表图标和跑
// 「拦截器 = 重写」这种搜索条件；但它**答不了**用户真正想看的两件事：
// ① 具体是哪一条规则命中的（叫「替换响应-测试」还是「替换响应-正式」）；
// ② 命中了**几次**（同一个规则在请求侧+响应侧各命中一次就是 2 次）。
//
// 所以在**不动** Interceptors 的前提下新增这层明细：
// - Interceptors ：类别集合（老字段，格式与语义**逐字节不变**，
// 列表图标与搜索语法仍吃它，改结构会让既有条件静默失配）；
// - InterceptorHits ：精确到规则的命中明细 + 次数，供详情「拦截器(N次)」页签与「打开该规则」使用。
//
// 为什么不做成一个字段（把类别集合也塞进明细里让前端推导）：
// 「去重的类别」与「要计数的明细」是两种语义，合成一个之后
// `addInterceptor` 的去重逻辑和 `Count++` 会互相打架，且搜索/图标那条历史链路要重写。
// 宁可多一个字段，也不动已经被依赖的旧契约。

import "strings"

// InterceptorHit 是「某个拦截器（精确到规则）在本会话命中过 N 次」。
//
// Name 允许为空：mapLocal / gate 这类规则**本来就没有名字**（MapLocalRule 只有
// Pattern/Target，网关更是连规则对象都没有）。此时由**前端**按 Kind 显示中文兜底标签 ——
// 展示文案统一留在前端一处，后端不下发中文，避免两边各写一份对照表迟早跑偏。
type InterceptorHit struct {
	// Kind 与 Interceptors 里的取值同源：gate / rewrite / mapLocal / breakpoint / mirror / script。
	Kind string `json:"kind"`
	// ID 是规则 id（Rule.ID / Breakpoint.ID / ExtRule.ID）。用于「打开」时定位到具体那条。
	// 无 id 的类别（mapLocal / gate）为空串 —— 此时靠 Name 区分不同规则。
	ID string `json:"id,omitempty"`
	// Name 是规则展示名（优先用户起的名字，其次匹配串）。空串表示「该规则无名」。
	Name string `json:"name,omitempty"`
	// Count 是实际命中次数（每调用一次 markInterceptor 累加 1，不做去重）。
	Count int `json:"count"`
	// ReqCount / RespCount 是**按方向**的命中次数。
	//
	// 为什么必须分方向：原来是「请求侧 + 响应侧」合并进同一个 Count，于是详情里
	// 请求页签和响应页签只能显示同一个总数，用户看不出是哪一侧被改过。
	// Count 保留为两侧之和（老前端 / 老存档照旧可用）；新前端按方向显示徽章。
	ReqCount  int `json:"reqCount,omitempty"`
	RespCount int `json:"respCount,omitempty"`
}

// 命中方向取值：与规则自身的 Kind（request / response）保持一致，避免两套词。
const (
	HitDirRequest  = "request"
	HitDirResponse = "response"
)

// interceptorNameFallback 按「用户起的名字 → 过滤表达式 → 匹配串」的顺序取展示名。
//
// 为什么要这一串兜底：用户建规则时 Name 是选填的，历史配置里大量规则名字为空；
// 直接下发空串会让「拦截器」页签出现一行没有名字的条目，用户根本认不出是哪条。
// 匹配串虽然长，但至少能对上号（与列表页显示规则摘要的取舍一致）。
func interceptorNameFallback(name, filter, pattern string) string {
	for _, s := range []string{name, filter, pattern} {
		if v := strings.TrimSpace(s); v != "" {
			return v
		}
	}
	return ""
}

// addInterceptorHit 累加一条命中明细：同 (Kind, ID, Name) 视为同一条规则，只把 Count 加一。
//
// 用三元组而不是只用 (Kind, ID) 当键，是因为 mapLocal / gate **没有 id**：
// 只按 (Kind, ID) 归并会把「example.com → 127.0.0.1」和「*.cdn.x.com → D:/dist」
// 两条完全不同的映射规则合并成一条，次数还会叠在一起 —— 比不显示更误导。
func (f *Flow) addInterceptorHit(kind, id, name, dir string) {
	if f == nil {
		return
	}
	name = strings.TrimSpace(name)
	for i := range f.InterceptorHits {
		h := &f.InterceptorHits[i]
		if h.Kind == kind && h.ID == id && h.Name == name {
			h.Count++
			if dir == HitDirResponse {
				h.RespCount++
			} else {
				h.ReqCount++
			}
			return
		}
	}
	hit := InterceptorHit{Kind: kind, ID: id, Name: name, Count: 1}
	if dir == HitDirResponse {
		hit.RespCount = 1
	} else {
		hit.ReqCount = 1
	}
	f.InterceptorHits = append(f.InterceptorHits, hit)
}

// markInterceptor 是命中拦截器时的**统一入口**：类别集合与明细**两个都打**。
//
// 为什么强制成对：老的 addInterceptor 负责「列表图标 + 搜索条件」，新的
// addInterceptorHit 负责「详情页签 + 次数」。如果让调用方各自记得调两个函数，
// 迟早有人只写一个 —— 那时页面会出现「图标亮着但页签是空的」这种自相矛盾的界面。
// 合成一个入口后，漏调就变成编译期不存在，而不是运行期的静默不一致。
func (f *Flow) markInterceptor(kind, id, name, dir string) {
	f.addInterceptor(kind)
	f.addInterceptorHit(kind, id, name, dir)
}
