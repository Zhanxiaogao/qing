package rest

import (
	"crypto/md5"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash"
	"strings"
)

// ResolveInheritance 从集合树中解析公共 Query、Headers、Auth 与 Script 继承。
// 返回合并后的请求副本，不修改原始入参。
func ResolveInheritance(roots []*CollectionNode, item APIItem) APIItem {
	if item.CollectionID == "" || len(roots) == 0 {
		return item
	}
	chain := findAncestorChain(roots, item.CollectionID, item.ID)
	if len(chain) == 0 {
		return item
	}

	out := item
	var inheritedQuery []KVItem
	var inheritedHeaders []KVItem
	effectiveAuth := AuthSpec{Mode: "none"}
	var inheritedScript string
	inheritedScriptOn := false

	for _, anc := range chain {
		if anc.Type == "api" || anc.Type == "ws" {
			continue
		}
		inheritedQuery = mergeKV(inheritedQuery, anc.Query)
		inheritedHeaders = mergeKV(inheritedHeaders, anc.Headers)
		if anc.Auth.Mode != "" && anc.Auth.Mode != "inherit" {
			effectiveAuth = anc.Auth
		}
		if anc.Script.IsEnabled && strings.TrimSpace(anc.Script.Code) != "" {
			inheritedScript = anc.Script.Code
			inheritedScriptOn = true
		}
	}

	out.URL.Query = mergeKV(inheritedQuery, item.URL.Query)
	out.Headers = mergeKV(inheritedHeaders, item.Headers)
	if item.Auth.Mode == "" || item.Auth.Mode == "inherit" {
		out.Auth = effectiveAuth
	}
	if !item.Script.IsEnabled && inheritedScriptOn && strings.TrimSpace(item.Script.Code) == "" {
		out.Script.IsEnabled = true
		out.Script.Code = inheritedScript
	}
	return out
}

// ResolveWSInheritance 从集合树中解析 WebSocket 连接的公共 Query、Headers 与 Auth 继承。
func ResolveWSInheritance(roots []*CollectionNode, cfg WSConfig) WSConfig {
	if cfg.CollectionID == "" || len(roots) == 0 {
		return cfg
	}
	chain := findAncestorChain(roots, cfg.CollectionID, cfg.ID)
	if len(chain) == 0 {
		return cfg
	}

	out := cfg
	var inheritedQuery []KVItem
	var inheritedHeaders []KVItem
	effectiveAuth := AuthSpec{Mode: "none"}

	for _, anc := range chain {
		if anc.Type == "api" || anc.Type == "ws" {
			continue
		}
		inheritedQuery = mergeKV(inheritedQuery, anc.Query)
		inheritedHeaders = mergeKV(inheritedHeaders, anc.Headers)
		if anc.Auth.Mode != "" && anc.Auth.Mode != "inherit" {
			effectiveAuth = anc.Auth
		}
	}

	out.URL.Query = mergeKV(inheritedQuery, cfg.URL.Query)
	out.Headers = mergeKV(inheritedHeaders, cfg.Headers)
	if cfg.Auth.Mode == "" || cfg.Auth.Mode == "inherit" {
		out.Auth = effectiveAuth
	}
	return out
}

func findAncestorChain(nodes []*CollectionNode, collID, itemID string) []*CollectionNode {
	for _, n := range nodes {
		if n.ID == collID {
			if itemID != "" {
				if path := findNodePath(n, itemID); len(path) > 0 {
					return path
				}
			}
			return []*CollectionNode{n}
		}
		if len(n.Items) > 0 {
			if path := findAncestorChain(n.Items, collID, itemID); len(path) > 0 {
				return append([]*CollectionNode{n}, path...)
			}
		}
	}
	return nil
}

func findNodePath(node *CollectionNode, targetID string) []*CollectionNode {
	if node.ID == targetID {
		return []*CollectionNode{node}
	}
	for _, child := range node.Items {
		if sub := findNodePath(child, targetID); len(sub) > 0 {
			return append([]*CollectionNode{node}, sub...)
		}
	}
	return nil
}

func mergeKV(base, override []KVItem) []KVItem {
	out := make([]KVItem, 0, len(base)+len(override))
	idxByKey := make(map[string]int, len(base))
	for _, kv := range base {
		k := strings.ToLower(strings.TrimSpace(kv.Key))
		if k != "" && !kv.Internal {
			idxByKey[k] = len(out)
		}
		out = append(out, kv)
	}
	for _, kv := range override {
		k := strings.ToLower(strings.TrimSpace(kv.Key))
		if k != "" && !kv.Internal {
			if idx, ok := idxByKey[k]; ok {
				out[idx] = kv
				continue
			}
			idxByKey[k] = len(out)
		}
		out = append(out, kv)
	}
	return out
}

// ApplyAuth 将 Basic / Bearer / APIKey 授权注入请求头或 Query。
func ApplyAuth(auth AuthSpec, vars map[string]string, proxyPort int, headers *[][2]string, query *[]KVItem) {
	switch strings.ToLower(strings.TrimSpace(auth.Mode)) {
	case "basic":
		if auth.Basic == nil {
			return
		}
		user := ResolveVars(auth.Basic.Key, vars, proxyPort)
		pass := ResolveVars(auth.Basic.Value, vars, proxyPort)
		tok := base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
		setOrAppendHeader(headers, "Authorization", "Basic "+tok)
	case "bearer":
		if auth.Bearer == nil {
			return
		}
		tok := ResolveVars(auth.Bearer.Token, vars, proxyPort)
		if tok != "" {
			setOrAppendHeader(headers, "Authorization", "Bearer "+tok)
		}
	case "apikey":
		if auth.APIKey == nil {
			return
		}
		k := ResolveVars(auth.APIKey.Key, vars, proxyPort)
		v := ResolveVars(auth.APIKey.Value, vars, proxyPort)
		if k == "" {
			return
		}
		if auth.APIKey.Type == 1 {
			*query = append(*query, KVItem{Key: k, Value: v})
		} else {
			setOrAppendHeader(headers, k, v)
		}
	case "digest":
		// 若用户手动填了 nonce，预发送一次 Digest 头；否则等 401 质询自动计算重发。
		if auth.Digest != nil && auth.Digest.Nonce != "" {
			// 由调用方按最终 method + requestURI 生成
		}
	}
}

func setOrAppendHeader(headers *[][2]string, key, val string) {
	for i, h := range *headers {
		if strings.EqualFold(h[0], key) {
			(*headers)[i][1] = val
			return
		}
	}
	*headers = append(*headers, [2]string{key, val})
}

// ComputeDigestHeader 根据 RFC 7616 解析 WWW-Authenticate 并构造 Authorization 头。
func ComputeDigestHeader(d DigestAuthData, challengeHeader, method, requestURI string, vars map[string]string, proxyPort int) (string, bool) {
	params := parseDigestChallenge(challengeHeader)
	realm := ResolveVars(d.Realm, vars, proxyPort)
	if realm == "" {
		realm = params["realm"]
	}
	nonce := ResolveVars(d.Nonce, vars, proxyPort)
	if nonce == "" {
		nonce = params["nonce"]
	}
	if nonce == "" {
		return "", false
	}
	alg := strings.ToLower(strings.TrimSpace(d.Algorithm))
	if alg == "" {
		alg = strings.ToLower(strings.TrimSpace(params["algorithm"]))
	}
	if alg == "" {
		alg = "md5"
	}
	qop := strings.TrimSpace(d.Qop)
	if qop == "" {
		qop = pickQop(params["qop"])
	}
	opaque := ResolveVars(d.Opaque, vars, proxyPort)
	if opaque == "" {
		opaque = params["opaque"]
	}
	user := ResolveVars(d.Username, vars, proxyPort)
	pass := ResolveVars(d.Password, vars, proxyPort)
	nc := strings.TrimSpace(d.NonceCount)
	if nc == "" {
		nc = "00000001"
	}
	cnonce := ResolveVars(d.ClientNonce, vars, proxyPort)
	if cnonce == "" {
		cnonce = randAlpha(16)
	}

	hashFn := selectDigestHash(alg)
	ha1 := hashFn(fmt.Sprintf("%s:%s:%s", user, realm, pass))
	if strings.HasSuffix(alg, "-sess") || strings.HasSuffix(alg, "sess") {
		ha1 = hashFn(fmt.Sprintf("%s:%s:%s", ha1, nonce, cnonce))
	}
	ha2 := hashFn(fmt.Sprintf("%s:%s", strings.ToUpper(method), requestURI))

	var resp string
	if qop != "" {
		resp = hashFn(fmt.Sprintf("%s:%s:%s:%s:%s:%s", ha1, nonce, nc, cnonce, qop, ha2))
	} else {
		resp = hashFn(fmt.Sprintf("%s:%s:%s", ha1, nonce, ha2))
	}

	var parts []string
	parts = append(parts, fmt.Sprintf(`username="%s"`, escapeDigestVal(user)))
	parts = append(parts, fmt.Sprintf(`realm="%s"`, escapeDigestVal(realm)))
	parts = append(parts, fmt.Sprintf(`nonce="%s"`, escapeDigestVal(nonce)))
	parts = append(parts, fmt.Sprintf(`uri="%s"`, escapeDigestVal(requestURI)))
	parts = append(parts, fmt.Sprintf(`algorithm=%s`, formatAlgHeader(alg)))
	if qop != "" {
		parts = append(parts, fmt.Sprintf(`qop=%s`, qop))
		parts = append(parts, fmt.Sprintf(`nc=%s`, nc))
		parts = append(parts, fmt.Sprintf(`cnonce="%s"`, escapeDigestVal(cnonce)))
	}
	parts = append(parts, fmt.Sprintf(`response="%s"`, resp))
	if opaque != "" {
		parts = append(parts, fmt.Sprintf(`opaque="%s"`, escapeDigestVal(opaque)))
	}
	return "Digest " + strings.Join(parts, ", "), true
}

func selectDigestHash(alg string) func(string) string {
	norm := strings.ToLower(strings.ReplaceAll(alg, "-", ""))
	var newH func() hash.Hash
	switch {
	case strings.HasPrefix(norm, "sha512256"):
		newH = sha512.New512_256
	case strings.HasPrefix(norm, "sha512"):
		newH = sha512.New
	case strings.HasPrefix(norm, "sha256"):
		newH = sha256.New
	default:
		newH = md5.New
	}
	return func(s string) string {
		h := newH()
		_, _ = h.Write([]byte(s))
		return hex.EncodeToString(h.Sum(nil))
	}
}

func formatAlgHeader(alg string) string {
	switch strings.ToLower(strings.ReplaceAll(alg, "-", "")) {
	case "md5sess":
		return "MD5-sess"
	case "sha256":
		return "SHA-256"
	case "sha256sess":
		return "SHA-256-sess"
	case "sha512":
		return "SHA-512"
	case "sha512sess":
		return "SHA-512-sess"
	case "sha512256":
		return "SHA-512-256"
	case "sha512256sess":
		return "SHA-512-256-sess"
	default:
		return "MD5"
	}
}

func pickQop(raw string) string {
	for _, p := range strings.Split(raw, ",") {
		if strings.TrimSpace(p) == "auth" {
			return "auth"
		}
	}
	return ""
}

func escapeDigestVal(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

func parseDigestChallenge(hdr string) map[string]string {
	out := make(map[string]string)
	s := strings.TrimSpace(hdr)
	if len(s) >= 6 && strings.EqualFold(s[:6], "Digest") {
		s = strings.TrimSpace(s[6:])
	}
	for len(s) > 0 {
		eq := strings.IndexByte(s, '=')
		if eq < 0 {
			break
		}
		k := strings.ToLower(strings.TrimSpace(s[:eq]))
		s = strings.TrimSpace(s[eq+1:])
		var v string
		if strings.HasPrefix(s, `"`) {
			s = s[1:]
			var b strings.Builder
			esc := false
			end := len(s)
			for i := 0; i < len(s); i++ {
				if esc {
					b.WriteByte(s[i])
					esc = false
					continue
				}
				if s[i] == '\\' {
					esc = true
					continue
				}
				if s[i] == '"' {
					end = i + 1
					break
				}
				b.WriteByte(s[i])
			}
			v = b.String()
			s = strings.TrimSpace(s[end:])
			s = strings.TrimPrefix(s, ",")
			s = strings.TrimSpace(s)
		} else {
			comma := strings.IndexByte(s, ',')
			if comma < 0 {
				v = strings.TrimSpace(s)
				s = ""
			} else {
				v = strings.TrimSpace(s[:comma])
				s = strings.TrimSpace(s[comma+1:])
			}
		}
		out[k] = v
	}
	return out
}
