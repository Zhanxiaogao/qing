package rest

// KVItem 表示请求参数或请求头中的一条键值项。
type KVItem struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Disabled bool   `json:"disabled,omitempty"`
	Internal bool   `json:"internal,omitempty"`
	Desc     string `json:"desc,omitempty"`
}

// MultipartItem 表示 multipart/form-data 的一个分片。
// Type: 0=单行文本, 1=多行文本, 2=文件。
type MultipartItem struct {
	Type       int      `json:"type"`
	Name       string   `json:"name"`
	Payload    string   `json:"payload,omitempty"`
	FileName   string   `json:"fileName,omitempty"`
	ContentB64 string   `json:"contentBase64,omitempty"`
	Headers    []KVItem `json:"headers,omitempty"`
	ThemeType  int      `json:"themeType,omitempty"`
	Disabled   bool     `json:"disabled,omitempty"`
}

// BodySpec 描述 HTTP 请求体，支持 8 种互斥模式。
type BodySpec struct {
	Mode       string          `json:"mode"` // none|text|json|xml|raw|multipart|urlencode|binary
	Text       string          `json:"text,omitempty"`
	Urlencodes []KVItem        `json:"urlencodes,omitempty"`
	Multiparts []MultipartItem `json:"multiparts,omitempty"`
	Path       string          `json:"path,omitempty"`
	FileName   string          `json:"fileName,omitempty"`
	ContentB64 string          `json:"contentBase64,omitempty"`
}

// BasicAuthData 为 Basic Auth 参数。
type BasicAuthData struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// BearerAuthData 为 Bearer Token 参数。
type BearerAuthData struct {
	Token string `json:"token"`
}

// APIKeyAuthData 为 API Key 参数（Type: 0=Header, 1=Query）。
type APIKeyAuthData struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Type  int    `json:"type"`
}

// DigestAuthData 为 RFC 7616 Digest Auth 参数。
type DigestAuthData struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	Realm       string `json:"realm,omitempty"`
	Nonce       string `json:"nonce,omitempty"`
	Algorithm   string `json:"algorithm,omitempty"`
	Qop         string `json:"qop,omitempty"`
	NonceCount  string `json:"nonceCount,omitempty"`
	ClientNonce string `json:"clientNonce,omitempty"`
	Opaque      string `json:"opaque,omitempty"`
	Resend      *bool  `json:"resend,omitempty"`
}

// AuthSpec 描述请求授权配置。
type AuthSpec struct {
	Mode   string          `json:"mode"` // inherit|none|basic|bearer|apikey|digest
	Basic  *BasicAuthData  `json:"basic,omitempty"`
	Bearer *BearerAuthData `json:"bearer,omitempty"`
	APIKey *APIKeyAuthData `json:"apikey,omitempty"`
	Digest *DigestAuthData `json:"digest,omitempty"`
}

// ExtractRule 定义零代码后置响应变量提取规则。
type ExtractRule struct {
	Enabled   bool   `json:"enabled"`
	Source    string `json:"source"`    // jsonpath|regex|header|cookie
	Expr      string `json:"expr"`      // 路径、正则、Header 名或 Cookie 名
	VarName   string `json:"varName"`   // 目标环境变量名
	TargetEnv string `json:"targetEnv"` // ""=当前激活环境(无则全局), "global"=全局
}

// ScriptSpec 定义前置/后置脚本及可视化后置提取规则。
type ScriptSpec struct {
	IsEnabled bool          `json:"isEnabled"`
	Runtime   string        `json:"runtime,omitempty"` // auto|python|node
	Code      string        `json:"code,omitempty"`
	WordWrap  bool          `json:"wordWrap,omitempty"`
	Extracts  []ExtractRule `json:"extracts,omitempty"`
}

// ProxySetting 描述单条 API 请求的代理策略。
type ProxySetting struct {
	Type  string `json:"type"` // system|debug|none|custom
	Value string `json:"value,omitempty"`
}

// RequestSettings 描述单个 API 请求的行为设置。
type RequestSettings struct {
	Protocol        string       `json:"protocol"` // auto|http1|http2
	Proxy           ProxySetting `json:"proxy"`
	MaxRedirect     int          `json:"maxRedirect"`
	AutoSave        bool         `json:"autoSave"`
	AutoCookie      bool         `json:"autoCookie"`
	AutoID          bool         `json:"autoId"`
	SSLVerify       bool         `json:"sslVerify"`
	OmitEqualSign   bool         `json:"omitEqualSign"`
	URLAutocomplete *bool        `json:"urlAutocomplete,omitempty"`
	TimeoutMs       int          `json:"timeoutMs"`
}

// URLSpec 描述拆分后的请求 URL。
type URLSpec struct {
	Base     string   `json:"base"`
	Fragment string   `json:"fragment,omitempty"`
	Query    []KVItem `json:"query,omitempty"`
}

// DocSpec 描述接口或集合的 Markdown 文档。
type DocSpec struct {
	Content   string `json:"content"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
}

// APIItem 描述一个完整的 HTTP API 请求定义。
type APIItem struct {
	ID                  string          `json:"id"`
	Type                string          `json:"type"` // api
	Name                string          `json:"name"`
	Method              string          `json:"method"`
	URL                 URLSpec         `json:"url"`
	Headers             []KVItem        `json:"headers,omitempty"`
	ShowInternalHeaders bool            `json:"showInternalHeaders,omitempty"`
	Body                BodySpec        `json:"body"`
	Auth                AuthSpec        `json:"auth"`
	Script              ScriptSpec      `json:"script"`
	Documentation       DocSpec         `json:"documentation"`
	Settings            RequestSettings `json:"settings"`
	CollectionID        string          `json:"collectionId,omitempty"`
	UpdatedAt           int64           `json:"updatedAt,omitempty"`
}

// CollectionNode 表示集合树节点（集合 / 文件夹 / API）。
type CollectionNode struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Type          string            `json:"type"` // collection|folder|api
	Query         []KVItem          `json:"query,omitempty"`
	Headers       []KVItem          `json:"headers,omitempty"`
	Auth          AuthSpec          `json:"auth,omitempty"`
	Script        ScriptSpec        `json:"script,omitempty"`
	Documentation DocSpec           `json:"documentation,omitempty"`
	API           *APIItem          `json:"api,omitempty"`
	Items         []*CollectionNode `json:"items,omitempty"`
	UpdatedAt     int64             `json:"updatedAt,omitempty"`
}

// EnvVar 表示单条环境变量。
type EnvVar struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Secret  bool   `json:"secret,omitempty"`
	Enabled bool   `json:"enabled"`
}

// Environment 表示一套环境变量（全局环境固定 ID 为 environment-global）。
type Environment struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Tag       string   `json:"tag,omitempty"`
	Variables []EnvVar `json:"variables"`
}

// EnvStoreData 是环境变量持久化结构。
type EnvStoreData struct {
	Environments []Environment `json:"environments"`
	ActivatedID  string        `json:"activatedId"`
}

// BuiltinVarInfo 描述内置动态变量元信息及实时示例值。
type BuiltinVarInfo struct {
	Name    string `json:"name"`
	Desc    string `json:"desc"`
	Example string `json:"example"`
}

// CookieEntry 描述一条 Cookie Jar 记录。
type CookieEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain"`
	HostOnly bool   `json:"hostOnly,omitempty"`
	Path     string `json:"path"`
	Expires  int64  `json:"expires,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	HTTPOnly bool   `json:"httpOnly,omitempty"`
}

// TimingMetrics 记录 8 段请求耗时、TLS 协商与传输字节统计。
type TimingMetrics struct {
	RedirectMs         float64 `json:"redirectMs"`
	DNSMs              float64 `json:"dnsMs"`
	ConnectMs          float64 `json:"connectMs"`
	TLSMs              float64 `json:"tlsMs"`
	SendMs             float64 `json:"sendMs"`
	TTFBMs             float64 `json:"ttfbMs"`
	DownloadMs         float64 `json:"downloadMs"`
	OtherMs            float64 `json:"otherMs"`
	TotalMs            float64 `json:"totalMs"`
	ReqStartMs         int64   `json:"reqStartMs"`
	ReqEndMs           int64   `json:"reqEndMs"`
	RespStartMs        int64   `json:"respStartMs"`
	RespEndMs          int64   `json:"respEndMs"`
	SocketReused       bool    `json:"socketReused"`
	RemoteAddr         string  `json:"remoteAddr,omitempty"`
	TLSVersion         string  `json:"tlsVersion,omitempty"`
	CipherSuite        string  `json:"cipherSuite,omitempty"`
	ALPN               string  `json:"alpn,omitempty"`
	ReqHeaderBytes     int64   `json:"reqHeaderBytes"`
	ReqBodyBytes       int64   `json:"reqBodyBytes"`
	RespHeaderBytes    int64   `json:"respHeaderBytes"`
	RespBodyBytes      int64   `json:"respBodyBytes"`
	RespBodyUnzipBytes int64   `json:"respBodyUnzipBytes"`
	RequestID          string  `json:"requestId,omitempty"`
}

// RedirectHop 描述一次重定向跳转记录。
type RedirectHop struct {
	URL        string      `json:"url"`
	StatusCode int         `json:"statusCode"`
	Location   string      `json:"location"`
	DurationMs float64     `json:"durationMs"`
	Headers    [][2]string `json:"headers,omitempty"`
}

// SSEEvent 描述一条 SSE 服务端推送事件。
type SSEEvent struct {
	ID     string `json:"id,omitempty"`
	Event  string `json:"event,omitempty"`
	Data   string `json:"data"`
	TimeMs int64  `json:"timeMs"`
}

// RawSentRequest 记录实际发出的最终请求快照（变量替换与授权注入之后）。
type RawSentRequest struct {
	Method     string      `json:"method"`
	URL        string      `json:"url"`
	Protocol   string      `json:"protocol"`
	Headers    [][2]string `json:"headers,omitempty"`
	Body       string      `json:"body,omitempty"`
	BodyBase64 string      `json:"bodyBase64,omitempty"`
}

// SendResult 描述单次 API 发送的完整结果。
type SendResult struct {
	ID              string            `json:"id"`
	Timestamp       int64             `json:"timestamp"`
	StatusCode      int               `json:"statusCode"`
	StatusText      string            `json:"statusText,omitempty"`
	Protocol        string            `json:"protocol,omitempty"`
	Headers         [][2]string       `json:"headers,omitempty"`
	Trailers        [][2]string       `json:"trailers,omitempty"`
	Body            string            `json:"body,omitempty"`
	BodyBase64      string            `json:"bodyBase64,omitempty"`
	IsBinary        bool              `json:"isBinary,omitempty"`
	IsSSE           bool              `json:"isSSE,omitempty"`
	SSEEvents       []SSEEvent        `json:"sseEvents,omitempty"`
	Mime            string            `json:"mime,omitempty"`
	Size            int64             `json:"size"`
	ReqSent         *RawSentRequest   `json:"reqSent,omitempty"`
	Metrics         TimingMetrics     `json:"metrics"`
	Redirects       []RedirectHop     `json:"redirects,omitempty"`
	Logs            []string          `json:"logs,omitempty"`
	ExtractedVars   map[string]string `json:"extractedVars,omitempty"`
	Truncated       bool              `json:"truncated,omitempty"`
	TruncatedReason string            `json:"truncatedReason,omitempty"`
	Error           string            `json:"error,omitempty"`
	Cancelled       bool              `json:"cancelled,omitempty"`
}

// HistoryEntry 描述一条 API 请求历史记录。
type HistoryEntry struct {
	ID         string      `json:"id"`
	Timestamp  int64       `json:"timestamp"`
	Name       string      `json:"name"`
	Method     string      `json:"method"`
	URL        string      `json:"url"`
	StatusCode int         `json:"statusCode"`
	Protocol   string      `json:"protocol,omitempty"`
	DurationMs float64     `json:"durationMs"`
	RespSize   int64       `json:"respSize"`
	Error      string      `json:"error,omitempty"`
	Request    APIItem     `json:"request"`
	Result     *SendResult `json:"result,omitempty"`
}

// RestTabState 保存前端打开的单个 REST 标签页状态。
type RestTabState struct {
	Key         string      `json:"key"`
	Kind        string      `json:"kind"` // api|coll|env
	RefID       string      `json:"refId,omitempty"`
	Title       string      `json:"title"`
	Dirty       bool        `json:"dirty,omitempty"`
	OriginAPI   *APIItem    `json:"originApi,omitempty"`
	API         *APIItem    `json:"api,omitempty"`
	RequestTab  string      `json:"requestTab,omitempty"`
	ResponseTab string      `json:"responseTab,omitempty"`
	Fraction    float64     `json:"fraction,omitempty"`
	LastResult  *SendResult `json:"lastResult,omitempty"`
}

// WorkspaceState 保存 REST 工作区打开的标签页、默认设置与自定义方法。
type WorkspaceState struct {
	Tabs          []RestTabState  `json:"tabs"`
	ActiveTabKey  string          `json:"activeTabKey,omitempty"`
	Defaults      RequestSettings `json:"defaults"`
	CustomMethods []string        `json:"customMethods,omitempty"`
	HistoryDays   int             `json:"historyDays"` // 0=永远, 3/7/30
}

// DefaultRequestSettings 返回出厂默认请求设置（TLS 校验按定板默认关闭）。
func DefaultRequestSettings() RequestSettings {
	urlAC := true
	return RequestSettings{
		Protocol:        "auto",
		Proxy:           ProxySetting{Type: "system"},
		MaxRedirect:     10,
		AutoSave:        true,
		AutoCookie:      true,
		AutoID:          true,
		SSLVerify:       false,
		OmitEqualSign:   true,
		URLAutocomplete: &urlAC,
		TimeoutMs:       60000,
	}
}
