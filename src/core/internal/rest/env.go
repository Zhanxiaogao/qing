package rest

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const GlobalEnvID = "environment-global"

// varPattern 同时匹配 <<var>> 与 {{var}} 两种常见变量模板语法，
// 避免导入外部集合后用户还要逐条重写变量引用。
var varPattern = regexp.MustCompile(`<<\s*([A-Za-z0-9_.$]+)\s*>>|\{\{\s*([A-Za-z0-9_.$]+)\s*\}\}`)

type builtinDef struct {
	name string
	desc string
	fn   func(proxyPort int) string
}

var builtinDefs = []builtinDef{
	{"$date", "当前日期 (yyyy-MM-dd)", func(int) string { return time.Now().Format("2006-01-02") }},
	{"$datetime", "当前日期时间 (yyyy-MM-dd HH:mm:ss)", func(int) string { return time.Now().Format("2006-01-02 15:04:05") }},
	{"$timestamp", "当前毫秒时间戳", func(int) string { return strconv.FormatInt(time.Now().UnixMilli(), 10) }},
	{"$timestampInSeconds", "当前秒级时间戳", func(int) string { return strconv.FormatInt(time.Now().Unix(), 10) }},
	{"$timestampISO", "当前 UTC ISO8601 时间", func(int) string { return time.Now().UTC().Format(time.RFC3339) }},
	{"$guid", "随机 UUID v4", func(int) string { return newUUIDv4() }},
	{"$randomIPv4", "随机 IPv4 地址", func(int) string {
		return fmt.Sprintf("%d.%d.%d.%d", randInt(1, 223), randInt(0, 255), randInt(0, 255), randInt(1, 254))
	}},
	{"$randomIPv6", "随机 IPv6 地址", func(int) string {
		parts := make([]string, 8)
		for i := range parts {
			parts[i] = fmt.Sprintf("%04x", randInt(0, 0xffff))
		}
		return strings.Join(parts, ":")
	}},
	{"$randomMACAddress", "随机 MAC 地址", func(int) string {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		b[0] = (b[0] | 2) & 0xfe
		return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", b[0], b[1], b[2], b[3], b[4], b[5])
	}},
	{"$qingPort", "当前 qing 代理监听端口", func(p int) string {
		if p <= 0 {
			p = 9000
		}
		return strconv.Itoa(p)
	}},
	{"$randomHttpUrl", "随机 HTTP URL", func(int) string {
		return fmt.Sprintf("http://%s.example.com/%s", randAlpha(6), randAlpha(5))
	}},
	{"$randomHttpsUrl", "随机 HTTPS URL", func(int) string {
		return fmt.Sprintf("https://%s.example.com/%s", randAlpha(6), randAlpha(5))
	}},
	{"$randomImageUrl", "随机图片 URL", func(int) string {
		return fmt.Sprintf("https://picsum.photos/seed/%s/400/300", randAlpha(8))
	}},
	{"$randomBoolean", "随机布尔值 (true/false)", func(int) string {
		if randInt(0, 1) == 0 {
			return "false"
		}
		return "true"
	}},
	{"$randomInt1", "随机整数 (0-10)", func(int) string { return strconv.Itoa(randInt(0, 10)) }},
	{"$randomInt2", "随机整数 (0-100)", func(int) string { return strconv.Itoa(randInt(0, 100)) }},
	{"$randomInt3", "随机整数 (0-1000)", func(int) string { return strconv.Itoa(randInt(0, 1000)) }},
	{"$randomInt4", "随机整数 (0-10000)", func(int) string { return strconv.Itoa(randInt(0, 10000)) }},
	{"$randomLetterLower", "随机小写字母", func(int) string { return string(byte('a' + randInt(0, 25))) }},
	{"$randomLetterUpper", "随机大写字母", func(int) string { return string(byte('A' + randInt(0, 25))) }},
	{"$randomColor", "随机十六进制颜色", func(int) string {
		return fmt.Sprintf("#%02X%02X%02X", randInt(0, 255), randInt(0, 255), randInt(0, 255))
	}},
	{"$randomPassword", "随机 12 位密码", func(int) string {
		return randFromCharset(12, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!@#$%^&*")
	}},
	{"$randomUsername", "随机用户名", func(int) string { return "user_" + randAlpha(7) }},
	{"$randomEmail", "随机电子邮箱", func(int) string { return randAlpha(7) + "@example.com" }},
	{"$randomPhoneNumberCN", "随机中国大陆手机号", func(int) string {
		prefixes := []string{"138", "139", "150", "158", "186", "188", "199"}
		return prefixes[randInt(0, len(prefixes)-1)] + fmt.Sprintf("%08d", randInt(0, 99999999))
	}},
	{"$randomPhoneNumberUS", "随机美国手机号", func(int) string {
		return fmt.Sprintf("(%03d) %03d-%04d", randInt(200, 999), randInt(200, 999), randInt(0, 9999))
	}},
	{"$randomLatitude", "随机纬度", func(int) string {
		return fmt.Sprintf("%.6f", float64(randInt(-90000000, 90000000))/1e6)
	}},
	{"$randomLongitude", "随机经度", func(int) string {
		return fmt.Sprintf("%.6f", float64(randInt(-180000000, 180000000))/1e6)
	}},
	{"$randomJustTime", "随机时间 (HH:mm)", func(int) string {
		return fmt.Sprintf("%02d:%02d", randInt(0, 23), randInt(0, 59))
	}},
	{"$randomMonth", "随机月份", func(int) string {
		months := []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
		return months[randInt(0, len(months)-1)]
	}},
	{"$randomWeekday", "随机星期", func(int) string {
		days := []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
		return days[randInt(0, len(days)-1)]
	}},
	{"$randomCurrencyCode", "随机货币代码 (ISO-4217)", func(int) string {
		codes := []string{"USD", "CNY", "EUR", "JPY", "GBP", "HKD", "AUD", "CAD", "SGD", "CHF"}
		return codes[randInt(0, len(codes)-1)]
	}},
	{"$randomCurrencyName", "随机货币名称", func(int) string {
		names := []string{"US Dollar", "Chinese Yuan", "Euro", "Japanese Yen", "British Pound", "Hong Kong Dollar", "Australian Dollar", "Canadian Dollar"}
		return names[randInt(0, len(names)-1)]
	}},
}

var builtinMap = func() map[string]builtinDef {
	m := make(map[string]builtinDef, len(builtinDefs))
	for _, d := range builtinDefs {
		m[d.name] = d
	}
	return m
}()

// BuiltinVarInfos 返回内置动态变量列表与实时示例值。
func BuiltinVarInfos(proxyPort int) []BuiltinVarInfo {
	out := make([]BuiltinVarInfo, 0, len(builtinDefs))
	for _, d := range builtinDefs {
		out = append(out, BuiltinVarInfo{
			Name:    d.name,
			Desc:    d.desc,
			Example: d.fn(proxyPort),
		})
	}
	return out
}

// EffectiveEnvMap 计算当前生效的环境变量扁平映射（激活环境 > 全局环境）。
func EffectiveEnvMap(data EnvStoreData) map[string]string {
	out := make(map[string]string)
	for _, env := range data.Environments {
		if env.ID == GlobalEnvID {
			for _, v := range env.Variables {
				if v.Enabled && v.Name != "" {
					out[v.Name] = v.Value
				}
			}
			break
		}
	}
	if data.ActivatedID != "" && data.ActivatedID != GlobalEnvID {
		for _, env := range data.Environments {
			if env.ID == data.ActivatedID {
				for _, v := range env.Variables {
					if v.Enabled && v.Name != "" {
						out[v.Name] = v.Value
					}
				}
				break
			}
		}
	}
	return out
}

// ResolveVars 替换文本中的 <<var>> 与 {{var}} 引用。
// 优先级：用户环境变量 > 内置动态变量；未命中保留原占位符。
func ResolveVars(input string, vars map[string]string, proxyPort int) string {
	if input == "" || (!strings.Contains(input, "<<") && !strings.Contains(input, "{{")) {
		return input
	}
	return varPattern.ReplaceAllStringFunc(input, func(match string) string {
		sub := varPattern.FindStringSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		name := sub[1]
		if name == "" {
			name = sub[2]
		}
		if val, ok := vars[name]; ok {
			return val
		}
		if def, ok := builtinMap[name]; ok {
			return def.fn(proxyPort)
		}
		return match
	})
}

// StripJSONComments 安全剥离 JSON 字符串字面量之外的 // 与 /* ... */ 注释。
func StripJSONComments(s string) string {
	if !strings.Contains(s, "//") && !strings.Contains(s, "/*") {
		return s
	}
	var out strings.Builder
	out.Grow(len(s))
	inString := false
	escaped := false
	n := len(s)
	for i := 0; i < n; i++ {
		c := s[i]
		if inString {
			out.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			out.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < n {
			next := s[i+1]
			if next == '/' {
				i += 2
				for i < n && s[i] != '\n' {
					i++
				}
				if i < n && s[i] == '\n' {
					out.WriteByte('\n')
				}
				continue
			}
			if next == '*' {
				i += 2
				for i+1 < n && !(s[i] == '*' && s[i+1] == '/') {
					if s[i] == '\n' {
						out.WriteByte('\n')
					}
					i++
				}
				if i+1 < n {
					i++
				}
				continue
			}
		}
		out.WriteByte(c)
	}
	return out.String()
}

func newUUIDv4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func randInt(min, max int) int {
	if max <= min {
		return min
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
	if err != nil {
		return min
	}
	return min + int(n.Int64())
}

func randAlpha(n int) string {
	return randFromCharset(n, "abcdefghijklmnopqrstuvwxyz0123456789")
}

func randFromCharset(n int, charset string) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = charset[randInt(0, len(charset)-1)]
	}
	return string(b)
}
