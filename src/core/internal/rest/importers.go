package rest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"qing/core/internal/i18n"
)

// ParseCurl 解析 cURL 命令为 APIItem（覆盖 25+ 常用选项、多行续行与 Windows/POSIX 引号）。
func ParseCurl(raw string) (APIItem, error) {
	tokens := tokenizeShell(raw)
	if len(tokens) == 0 {
		return APIItem{}, errors.New(i18n.TActive(i18n.KeyCoreRestImpCurlEmpty))
	}
	cmd := strings.ToLower(tokens[0])
	if cmd == "curl" || cmd == "curl.exe" {
		tokens = tokens[1:]
	}
	if len(tokens) == 0 {
		return APIItem{}, errors.New(i18n.TActive(i18n.KeyCoreRestImpCurlNoUrl))
	}

	item := APIItem{
		ID:       newUUIDv4(),
		Type:     "api",
		Name:     i18n.TActive(i18n.KeyCoreRestImpCurlReqName),
		Method:   "",
		Body:     BodySpec{Mode: "none"},
		Auth:     AuthSpec{Mode: "none"},
		Settings: DefaultRequestSettings(),
	}

	var targetURL string
	var dataList []string
	var urlencodedList []string
	var formParts []MultipartItem
	var forceGet, isHead, isJSON bool
	var hasDataBinary bool

	takeVal := func(i int, inline string) (string, int, bool) {
		if inline != "" {
			return inline, i, true
		}
		if i+1 < len(tokens) {
			return tokens[i+1], i + 1, true
		}
		return "", i, false
	}

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if !strings.HasPrefix(tok, "-") || tok == "-" {
			if targetURL == "" {
				targetURL = tok
			}
			continue
		}
		flag, inline, hasEq := strings.Cut(tok, "=")
		if !hasEq {
			inline = ""
		}
		switch flag {
		case "-X", "--request":
			v, ni, ok := takeVal(i, inline)
			if ok {
				item.Method = strings.ToUpper(strings.TrimSpace(v))
				i = ni
			}
		case "--url":
			v, ni, ok := takeVal(i, inline)
			if ok {
				targetURL = v
				i = ni
			}
		case "-H", "--header":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				if k, val, okH := strings.Cut(v, ":"); okH {
					item.Headers = append(item.Headers, KVItem{
						Key:   strings.TrimSpace(k),
						Value: strings.TrimSpace(val),
					})
				}
			}
		case "-A", "--user-agent":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				item.Headers = append(item.Headers, KVItem{Key: "User-Agent", Value: v})
			}
		case "-b", "--cookie":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				item.Headers = append(item.Headers, KVItem{Key: "Cookie", Value: v})
			}
		case "-d", "--data", "--data-raw", "--data-ascii":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				dataList = append(dataList, v)
			}
		case "--data-binary":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				hasDataBinary = true
				dataList = append(dataList, v)
			}
		case "--data-urlencode":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				urlencodedList = append(urlencodedList, v)
			}
		case "--json":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				isJSON = true
				dataList = append(dataList, v)
			}
		case "-F", "--form":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				if k, val, okF := strings.Cut(v, "="); okF {
					if strings.HasPrefix(val, "@") {
						formParts = append(formParts, MultipartItem{
							Type:    2,
							Name:    k,
							Payload: strings.TrimPrefix(val, "@"),
						})
					} else {
						formParts = append(formParts, MultipartItem{
							Type:    0,
							Name:    k,
							Payload: val,
						})
					}
				}
			}
		case "-T", "--upload-file":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				if item.Method == "" {
					item.Method = "PUT"
				}
				item.Body = BodySpec{Mode: "binary", Path: v}
			}
		case "-G", "--get":
			forceGet = true
		case "-I", "--head":
			isHead = true
		case "-u", "--user":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				u, p, _ := strings.Cut(v, ":")
				if item.Auth.Mode == "digest" {
					item.Auth.Digest = &DigestAuthData{Username: u, Password: p}
				} else {
					item.Auth = AuthSpec{Mode: "basic", Basic: &BasicAuthData{Key: u, Value: p}}
				}
			}
		case "--basic":
			if item.Auth.Mode == "none" {
				item.Auth.Mode = "basic"
			}
		case "--digest":
			if item.Auth.Basic != nil {
				item.Auth = AuthSpec{Mode: "digest", Digest: &DigestAuthData{
					Username: item.Auth.Basic.Key,
					Password: item.Auth.Basic.Value,
				}}
			} else {
				item.Auth = AuthSpec{Mode: "digest", Digest: &DigestAuthData{}}
			}
		case "--oauth2-bearer":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				item.Auth = AuthSpec{Mode: "bearer", Bearer: &BearerAuthData{Token: v}}
			}
		case "-x", "--proxy":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				item.Settings.Proxy = ProxySetting{Type: "custom", Value: v}
			}
		case "--http1.1":
			item.Settings.Protocol = "http1"
		case "--http2":
			item.Settings.Protocol = "http2"
		case "--max-redirs":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				var n int
				_, _ = fmt.Sscanf(v, "%d", &n)
				if n >= 0 {
					item.Settings.MaxRedirect = n
				}
			}
		case "-k", "--insecure":
			item.Settings.SSLVerify = false
		case "--no-keepalive":
			item.Headers = append(item.Headers, KVItem{Key: "Connection", Value: "close"})
		case "--connect-timeout", "--max-time":
			v, ni, ok := takeVal(i, inline)
			if ok {
				i = ni
				var sec float64
				_, _ = fmt.Sscanf(v, "%f", &sec)
				if sec > 0 {
					item.Settings.TimeoutMs = int(sec * 1000)
				}
			}
		}
	}

	if targetURL == "" {
		return APIItem{}, errors.New(i18n.TActive(i18n.KeyCoreRestImpCurlNoUrl))
	}
	item.URL = splitURLSpec(targetURL)
	if u, err := url.Parse(item.URL.Base); err == nil && u.Path != "" {
		item.Name = u.Path
	} else {
		item.Name = item.URL.Base
	}

	if isHead {
		item.Method = "HEAD"
	} else if forceGet {
		item.Method = "GET"
		for _, d := range dataList {
			if k, v, ok := strings.Cut(d, "="); ok {
				item.URL.Query = append(item.URL.Query, KVItem{Key: k, Value: v})
			}
		}
		for _, d := range urlencodedList {
			if k, v, ok := strings.Cut(d, "="); ok {
				item.URL.Query = append(item.URL.Query, KVItem{Key: k, Value: v})
			}
		}
	} else if len(formParts) > 0 {
		if item.Method == "" {
			item.Method = "POST"
		}
		item.Body = BodySpec{Mode: "multipart", Multiparts: formParts}
	} else if len(urlencodedList) > 0 {
		if item.Method == "" {
			item.Method = "POST"
		}
		var kvs []KVItem
		for _, d := range urlencodedList {
			k, v, _ := strings.Cut(d, "=")
			kvs = append(kvs, KVItem{Key: k, Value: v})
		}
		item.Body = BodySpec{Mode: "urlencode", Urlencodes: kvs}
	} else if len(dataList) > 0 {
		if item.Method == "" {
			item.Method = "POST"
		}
		joined := strings.Join(dataList, "&")
		ct := headerValue(item.Headers, "Content-Type")
		switch {
		case isJSON || strings.Contains(strings.ToLower(ct), "json") || looksLikeJSON(joined):
			item.Body = BodySpec{Mode: "json", Text: joined}
		case strings.Contains(strings.ToLower(ct), "x-www-form-urlencoded"):
			item.Body = BodySpec{Mode: "urlencode", Urlencodes: parseFormPairs(joined)}
		case strings.Contains(strings.ToLower(ct), "xml"):
			item.Body = BodySpec{Mode: "xml", Text: joined}
		case hasDataBinary && strings.HasPrefix(joined, "@"):
			item.Body = BodySpec{Mode: "binary", Path: strings.TrimPrefix(joined, "@")}
		default:
			item.Body = BodySpec{Mode: "text", Text: joined}
		}
	}

	if item.Method == "" {
		item.Method = "GET"
	}
	return item, nil
}

// ImportCollections 按格式（auto|curl|postman|openapi|har|qing）导入为集合树与可选环境。
func ImportCollections(format, content, nameHint string) ([]*CollectionNode, []Environment, error) {
	trim := strings.TrimSpace(content)
	if trim == "" {
		return nil, nil, errors.New(i18n.TActive(i18n.KeyCoreRestImpEmpty))
	}
	fmtLower := strings.ToLower(strings.TrimSpace(format))
	if fmtLower == "" || fmtLower == "auto" {
		fmtLower = detectImportFormat(trim)
	}

	switch fmtLower {
	case "curl":
		api, err := ParseCurl(trim)
		if err != nil {
			return nil, nil, err
		}
		if nameHint != "" {
			api.Name = nameHint
		}
		colID := newUUIDv4()
		api.CollectionID = colID
		col := &CollectionNode{
			ID:   colID,
			Name: nonEmpty(nameHint, i18n.TActive(i18n.KeyCoreRestImpCurlColl)),
			Type: "collection",
			Items: []*CollectionNode{{
				ID:   api.ID,
				Name: api.Name,
				Type: "api",
				API:  &api,
			}},
		}
		return []*CollectionNode{col}, nil, nil
	case "postman":
		return importPostman(trim)
	case "openapi", "swagger":
		return importOpenAPI(trim)
	case "har":
		return importHAR(trim, nameHint)
	case "qing":
		return importQing(trim)
	default:
		return nil, nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreRestImpBadFormat, "fmt", format))
	}
}

func detectImportFormat(trim string) string {
	low := strings.ToLower(trim)
	if strings.HasPrefix(low, "curl ") || strings.HasPrefix(low, "curl.exe ") || strings.HasPrefix(low, "curl\n") {
		return "curl"
	}
	if strings.HasPrefix(trim, "{") || strings.HasPrefix(trim, "[") {
		var m map[string]interface{}
		if json.Unmarshal([]byte(trim), &m) == nil {
			if info, ok := m["info"].(map[string]interface{}); ok {
				if s, _ := info["schema"].(string); strings.Contains(s, "postman") {
					return "postman"
				}
				if _, hasItem := m["item"]; hasItem {
					return "postman"
				}
			}
			if _, ok := m["openapi"]; ok {
				return "openapi"
			}
			if _, ok := m["swagger"]; ok {
				return "openapi"
			}
			if _, ok := m["log"]; ok {
				return "har"
			}
			return "qing"
		}
		return "qing"
	}
	if strings.Contains(low, "openapi:") || strings.Contains(low, "swagger:") {
		return "openapi"
	}
	return "curl"
}

func importQing(trim string) ([]*CollectionNode, []Environment, error) {
	if strings.HasPrefix(trim, "[") {
		var list []*CollectionNode
		if err := json.Unmarshal([]byte(trim), &list); err != nil {
			return nil, nil, err
		}
		return normalizeImportedCols(list), nil, nil
	}
	var wrap struct {
		Collections  []*CollectionNode `json:"collections"`
		Environments []Environment     `json:"environments"`
	}
	if err := json.Unmarshal([]byte(trim), &wrap); err == nil && len(wrap.Collections) > 0 {
		return normalizeImportedCols(wrap.Collections), wrap.Environments, nil
	}
	var single CollectionNode
	if err := json.Unmarshal([]byte(trim), &single); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestImpJsonFail, "err", err), err)
	}
	if single.ID == "" {
		single.ID = newUUIDv4()
	}
	if single.Type == "" {
		single.Type = "collection"
	}
	return normalizeImportedCols([]*CollectionNode{&single}), nil, nil
}

func normalizeImportedCols(nodes []*CollectionNode) []*CollectionNode {
	for _, n := range nodes {
		assignCollectionIDs(n, n.ID)
	}
	return nodes
}

func assignCollectionIDs(n *CollectionNode, rootID string) {
	if n == nil {
		return
	}
	if n.ID == "" {
		n.ID = newUUIDv4()
	}
	if rootID == "" {
		rootID = n.ID
	}
	if n.API != nil {
		if n.API.ID == "" {
			n.API.ID = n.ID
		}
		n.API.CollectionID = rootID
		if n.API.Settings.Protocol == "" {
			n.API.Settings = DefaultRequestSettings()
		}
	}
	for _, ch := range n.Items {
		assignCollectionIDs(ch, rootID)
	}
}

// importPostman 解析 Postman Collection v2.1 JSON。
func importPostman(trim string) ([]*CollectionNode, []Environment, error) {
	var doc struct {
		Info struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"info"`
		Item     []json.RawMessage `json:"item"`
		Variable []struct {
			Key      string `json:"key"`
			Value    string `json:"value"`
			Disabled bool   `json:"disabled"`
		} `json:"variable"`
	}
	if err := json.Unmarshal([]byte(trim), &doc); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestImpPostmanFail, "err", err), err)
	}
	colID := newUUIDv4()
	col := &CollectionNode{
		ID:            colID,
		Name:          nonEmpty(doc.Info.Name, i18n.TActive(i18n.KeyCoreRestImpPostmanColl)),
		Type:          "collection",
		Documentation: DocSpec{Content: doc.Info.Description},
	}
	for _, raw := range doc.Item {
		if node := parsePostmanItem(raw, colID, 2); node != nil {
			col.Items = append(col.Items, node)
		}
	}

	var envs []Environment
	if len(doc.Variable) > 0 {
		env := Environment{
			ID:   newUUIDv4(),
			Name: i18n.TActive(i18n.KeyCoreRestImpVarsSuffix, "name", col.Name),
			Tag:  "blue",
		}
		for _, v := range doc.Variable {
			if v.Key != "" {
				env.Variables = append(env.Variables, EnvVar{
					Name:    v.Key,
					Value:   v.Value,
					Enabled: !v.Disabled,
				})
			}
		}
		envs = append(envs, env)
	}
	return []*CollectionNode{col}, envs, nil
}

func parsePostmanItem(raw json.RawMessage, colID string, depth int) *CollectionNode {
	var item struct {
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Item        []json.RawMessage `json:"item"`
		Request     *struct {
			Method string          `json:"method"`
			URL    json.RawMessage `json:"url"`
			Header []struct {
				Key      string `json:"key"`
				Value    string `json:"value"`
				Disabled bool   `json:"disabled"`
			} `json:"header"`
			Body *struct {
				Mode       string `json:"mode"`
				Raw        string `json:"raw"`
				Urlencoded []struct {
					Key      string `json:"key"`
					Value    string `json:"value"`
					Disabled bool   `json:"disabled"`
				} `json:"urlencoded"`
				Formdata []struct {
					Key      string `json:"key"`
					Value    string `json:"value"`
					Type     string `json:"type"`
					Src      string `json:"src"`
					Disabled bool   `json:"disabled"`
				} `json:"formdata"`
				Options *struct {
					Raw *struct {
						Language string `json:"language"`
					} `json:"raw"`
				} `json:"options"`
			} `json:"body"`
			Auth *struct {
				Type   string `json:"type"`
				Bearer []struct {
					Key   string `json:"key"`
					Value string `json:"value"`
				} `json:"bearer"`
				Basic []struct {
					Key   string `json:"key"`
					Value string `json:"value"`
				} `json:"basic"`
				Apikey []struct {
					Key   string `json:"key"`
					Value string `json:"value"`
				} `json:"apikey"`
			} `json:"auth"`
		} `json:"request"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		return nil
	}
	if len(item.Item) > 0 && item.Request == nil {
		if depth >= MaxCollectionDepth {
			// 超过 4 层深度时把子项平铺进当前层
			folder := &CollectionNode{ID: newUUIDv4(), Name: nonEmpty(item.Name, i18n.TActive(i18n.KeyCoreRestImpFolder)), Type: "folder"}
			for _, sub := range item.Item {
				if n := parsePostmanItem(sub, colID, depth); n != nil && n.Type == "api" {
					folder.Items = append(folder.Items, n)
				}
			}
			return folder
		}
		folder := &CollectionNode{
			ID:            newUUIDv4(),
			Name:          nonEmpty(item.Name, i18n.TActive(i18n.KeyCoreRestImpFolder)),
			Type:          "folder",
			Documentation: DocSpec{Content: item.Description},
		}
		for _, sub := range item.Item {
			if n := parsePostmanItem(sub, colID, depth+1); n != nil {
				folder.Items = append(folder.Items, n)
			}
		}
		return folder
	}
	if item.Request == nil {
		return nil
	}

	apiID := newUUIDv4()
	api := APIItem{
		ID:           apiID,
		Type:         "api",
		Name:         nonEmpty(item.Name, i18n.TActive(i18n.KeyCoreRestImpUnnamedApi)),
		Method:       nonEmpty(strings.ToUpper(item.Request.Method), "GET"),
		URL:          parsePostmanURL(item.Request.URL),
		Body:         BodySpec{Mode: "none"},
		Auth:         AuthSpec{Mode: "inherit"},
		Settings:     DefaultRequestSettings(),
		CollectionID: colID,
	}
	for _, h := range item.Request.Header {
		api.Headers = append(api.Headers, KVItem{Key: h.Key, Value: h.Value, Disabled: h.Disabled})
	}
	if item.Request.Body != nil {
		b := item.Request.Body
		switch b.Mode {
		case "raw":
			lang := ""
			if b.Options != nil && b.Options.Raw != nil {
				lang = strings.ToLower(b.Options.Raw.Language)
			}
			switch lang {
			case "json":
				api.Body = BodySpec{Mode: "json", Text: b.Raw}
			case "xml":
				api.Body = BodySpec{Mode: "xml", Text: b.Raw}
			default:
				if looksLikeJSON(b.Raw) {
					api.Body = BodySpec{Mode: "json", Text: b.Raw}
				} else {
					api.Body = BodySpec{Mode: "text", Text: b.Raw}
				}
			}
		case "urlencoded":
			var kvs []KVItem
			for _, u := range b.Urlencoded {
				kvs = append(kvs, KVItem{Key: u.Key, Value: u.Value, Disabled: u.Disabled})
			}
			api.Body = BodySpec{Mode: "urlencode", Urlencodes: kvs}
		case "formdata":
			var parts []MultipartItem
			for _, f := range b.Formdata {
				if f.Type == "file" {
					parts = append(parts, MultipartItem{Type: 2, Name: f.Key, Payload: f.Src, Disabled: f.Disabled})
				} else {
					parts = append(parts, MultipartItem{Type: 0, Name: f.Key, Payload: f.Value, Disabled: f.Disabled})
				}
			}
			api.Body = BodySpec{Mode: "multipart", Multiparts: parts}
		}
	}
	if item.Request.Auth != nil {
		a := item.Request.Auth
		switch a.Type {
		case "bearer":
			tok := pmAuthVal(a.Bearer, "token")
			api.Auth = AuthSpec{Mode: "bearer", Bearer: &BearerAuthData{Token: tok}}
		case "basic":
			api.Auth = AuthSpec{Mode: "basic", Basic: &BasicAuthData{
				Key:   pmAuthVal(a.Basic, "username"),
				Value: pmAuthVal(a.Basic, "password"),
			}}
		case "apikey":
			inQ := 0
			if pmAuthVal(a.Apikey, "in") == "query" {
				inQ = 1
			}
			api.Auth = AuthSpec{Mode: "apikey", APIKey: &APIKeyAuthData{
				Key:   pmAuthVal(a.Apikey, "key"),
				Value: pmAuthVal(a.Apikey, "value"),
				Type:  inQ,
			}}
		}
	}
	return &CollectionNode{ID: apiID, Name: api.Name, Type: "api", API: &api}
}

func pmAuthVal(list []struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}, k string) string {
	for _, it := range list {
		if it.Key == k {
			return it.Value
		}
	}
	return ""
}

func parsePostmanURL(raw json.RawMessage) URLSpec {
	var str string
	if json.Unmarshal(raw, &str) == nil {
		return splitURLSpec(str)
	}
	var obj struct {
		Raw   string `json:"raw"`
		Query []struct {
			Key      string `json:"key"`
			Value    string `json:"value"`
			Disabled bool   `json:"disabled"`
		} `json:"query"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		u := splitURLSpec(obj.Raw)
		if len(obj.Query) > 0 {
			u.Query = nil
			for _, q := range obj.Query {
				u.Query = append(u.Query, KVItem{Key: q.Key, Value: q.Value, Disabled: q.Disabled})
			}
		}
		return u
	}
	return URLSpec{}
}

// importOpenAPI 解析 OpenAPI 3.x / Swagger 2.0 (JSON 或轻量 YAML)。
func importOpenAPI(trim string) ([]*CollectionNode, []Environment, error) {
	var doc map[string]interface{}
	if strings.HasPrefix(trim, "{") {
		if err := json.Unmarshal([]byte(trim), &doc); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestImpOpenapiFail, "err", err), err)
		}
	} else {
		doc = parseSimpleYAML(trim)
	}
	if doc == nil {
		return nil, nil, errors.New(i18n.TActive(i18n.KeyCoreRestImpOpenapiBad))
	}

	title := i18n.TActive(i18n.KeyCoreRestImpOpenapiColl)
	if info, ok := doc["info"].(map[string]interface{}); ok {
		if t, _ := info["title"].(string); t != "" {
			title = t
		}
	}
	baseURL := "https://api.example.com"
	if servers, ok := doc["servers"].([]interface{}); ok && len(servers) > 0 {
		if s0, ok := servers[0].(map[string]interface{}); ok {
			if u, _ := s0["url"].(string); u != "" {
				baseURL = strings.TrimRight(u, "/")
			}
		}
	} else if host, _ := doc["host"].(string); host != "" {
		scheme := "https"
		if schemes, ok := doc["schemes"].([]interface{}); ok && len(schemes) > 0 {
			if sc, _ := schemes[0].(string); sc != "" {
				scheme = sc
			}
		}
		bp, _ := doc["basePath"].(string)
		baseURL = strings.TrimRight(scheme+"://"+host+bp, "/")
	}

	colID := newUUIDv4()
	col := &CollectionNode{ID: colID, Name: title, Type: "collection"}
	folders := map[string]*CollectionNode{}

	paths, _ := doc["paths"].(map[string]interface{})
	for pathStr, rawOps := range paths {
		ops, ok := rawOps.(map[string]interface{})
		if !ok {
			continue
		}
		for method, rawOp := range ops {
			mUp := strings.ToUpper(method)
			switch mUp {
			case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
			default:
				continue
			}
			op, _ := rawOp.(map[string]interface{})
			summary, _ := op["summary"].(string)
			apiID := newUUIDv4()
			api := APIItem{
				ID:           apiID,
				Type:         "api",
				Name:         nonEmpty(summary, mUp+" "+pathStr),
				Method:       mUp,
				URL:          URLSpec{Base: "<<baseUrl>>" + pathStr},
				Body:         BodySpec{Mode: "none"},
				Auth:         AuthSpec{Mode: "inherit"},
				Settings:     DefaultRequestSettings(),
				CollectionID: colID,
			}
			if params, ok := op["parameters"].([]interface{}); ok {
				for _, rp := range params {
					pm, ok := rp.(map[string]interface{})
					if !ok {
						continue
					}
					pname, _ := pm["name"].(string)
					pin, _ := pm["in"].(string)
					if pin == "query" && pname != "" {
						api.URL.Query = append(api.URL.Query, KVItem{Key: pname, Value: ""})
					} else if pin == "header" && pname != "" {
						api.Headers = append(api.Headers, KVItem{Key: pname, Value: ""})
					}
				}
			}
			if rb, ok := op["requestBody"].(map[string]interface{}); ok {
				if contentMap, ok := rb["content"].(map[string]interface{}); ok {
					if _, hasJSON := contentMap["application/json"]; hasJSON {
						api.Body = BodySpec{Mode: "json", Text: "{\n  \n}"}
					}
				}
			}
			node := &CollectionNode{ID: apiID, Name: api.Name, Type: "api", API: &api}
			tagName := ""
			if tags, ok := op["tags"].([]interface{}); ok && len(tags) > 0 {
				tagName, _ = tags[0].(string)
			}
			if tagName != "" {
				f, ok := folders[tagName]
				if !ok {
					f = &CollectionNode{ID: newUUIDv4(), Name: tagName, Type: "folder"}
					folders[tagName] = f
					col.Items = append(col.Items, f)
				}
				f.Items = append(f.Items, node)
			} else {
				col.Items = append(col.Items, node)
			}
		}
	}

	env := Environment{
		ID:   newUUIDv4(),
		Name: i18n.TActive(i18n.KeyCoreRestImpEnvSuffix, "name", title),
		Tag:  "green",
		Variables: []EnvVar{
			{Name: "baseUrl", Value: baseURL, Enabled: true},
		},
	}
	return []*CollectionNode{col}, []Environment{env}, nil
}

// importHAR 解析 HAR 1.2 文件生成集合。
func importHAR(trim, nameHint string) ([]*CollectionNode, []Environment, error) {
	var har struct {
		Log struct {
			Entries []struct {
				Request struct {
					Method  string `json:"method"`
					URL     string `json:"url"`
					Headers []struct {
						Name  string `json:"name"`
						Value string `json:"value"`
					} `json:"headers"`
					PostData *struct {
						MimeType string `json:"mimeType"`
						Text     string `json:"text"`
					} `json:"postData"`
				} `json:"request"`
			} `json:"entries"`
		} `json:"log"`
	}
	if err := json.Unmarshal([]byte(trim), &har); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestImpHarFail, "err", err), err)
	}
	colID := newUUIDv4()
	col := &CollectionNode{
		ID:   colID,
		Name: nonEmpty(nameHint, i18n.TActive(i18n.KeyCoreRestImpHarColl)),
		Type: "collection",
	}
	for _, ent := range har.Log.Entries {
		uSpec := splitURLSpec(ent.Request.URL)
		apiID := newUUIDv4()
		name := uSpec.Base
		if pu, err := url.Parse(uSpec.Base); err == nil && pu.Path != "" {
			name = pu.Path
		}
		api := APIItem{
			ID:           apiID,
			Type:         "api",
			Name:         name,
			Method:       nonEmpty(strings.ToUpper(ent.Request.Method), "GET"),
			URL:          uSpec,
			Body:         BodySpec{Mode: "none"},
			Auth:         AuthSpec{Mode: "none"},
			Settings:     DefaultRequestSettings(),
			CollectionID: colID,
		}
		for _, h := range ent.Request.Headers {
			if strings.HasPrefix(h.Name, ":") {
				continue
			}
			api.Headers = append(api.Headers, KVItem{Key: h.Name, Value: h.Value})
		}
		if ent.Request.PostData != nil && ent.Request.PostData.Text != "" {
			mt := strings.ToLower(ent.Request.PostData.MimeType)
			switch {
			case strings.Contains(mt, "json"):
				api.Body = BodySpec{Mode: "json", Text: ent.Request.PostData.Text}
			case strings.Contains(mt, "x-www-form-urlencoded"):
				api.Body = BodySpec{Mode: "urlencode", Urlencodes: parseFormPairs(ent.Request.PostData.Text)}
			case strings.Contains(mt, "xml"):
				api.Body = BodySpec{Mode: "xml", Text: ent.Request.PostData.Text}
			default:
				api.Body = BodySpec{Mode: "text", Text: ent.Request.PostData.Text}
			}
		}
		col.Items = append(col.Items, &CollectionNode{ID: apiID, Name: api.Name, Type: "api", API: &api})
	}
	return []*CollectionNode{col}, nil, nil
}

// ---------- helpers ----------

func tokenizeShell(raw string) []string {
	// 统一处理三类续行符（\、^、`）
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\\\n", " ")
	s = strings.ReplaceAll(s, "^\n", " ")
	s = strings.ReplaceAll(s, "`\n", " ")

	var tokens []string
	var cur strings.Builder
	inToken := false
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if quote == '\'' {
				if c == '\'' {
					quote = 0
				} else {
					cur.WriteByte(c)
				}
				continue
			}
			// 双引号内支持 \" \\ \$
			if c == '\\' && i+1 < len(s) {
				next := s[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					cur.WriteByte(next)
					i++
					continue
				}
			}
			if c == '"' {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' {
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}
		if c == '$' && i+1 < len(s) && s[i+1] == '\'' {
			inToken = true
			i += 2
			for i < len(s) && s[i] != '\'' {
				if s[i] == '\\' && i+1 < len(s) {
					i++
					switch s[i] {
					case 'n':
						cur.WriteByte('\n')
					case 't':
						cur.WriteByte('\t')
					case 'r':
						cur.WriteByte('\r')
					default:
						cur.WriteByte(s[i])
					}
				} else {
					cur.WriteByte(s[i])
				}
				i++
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			inToken = true
			continue
		}
		if c == '\\' && i+1 < len(s) {
			inToken = true
			i++
			cur.WriteByte(s[i])
			continue
		}
		inToken = true
		cur.WriteByte(c)
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func splitURLSpec(raw string) URLSpec {
	s := strings.TrimSpace(raw)
	var frag string
	if idx := strings.IndexByte(s, '#'); idx >= 0 {
		frag = s[idx+1:]
		s = s[:idx]
	}
	var query []KVItem
	if idx := strings.IndexByte(s, '?'); idx >= 0 {
		qRaw := s[idx+1:]
		s = s[:idx]
		for _, part := range strings.Split(qRaw, "&") {
			if part == "" {
				continue
			}
			k, v, _ := strings.Cut(part, "=")
			dk, errK := url.QueryUnescape(k)
			if errK != nil {
				dk = k
			}
			dv, errV := url.QueryUnescape(v)
			if errV != nil {
				dv = v
			}
			query = append(query, KVItem{Key: dk, Value: dv})
		}
	}
	return URLSpec{Base: s, Fragment: frag, Query: query}
}

func parseFormPairs(raw string) []KVItem {
	var out []KVItem
	for _, part := range strings.Split(raw, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		dk, _ := url.QueryUnescape(k)
		dv, _ := url.QueryUnescape(v)
		out = append(out, KVItem{Key: dk, Value: dv})
	}
	return out
}

func headerValue(hdrs []KVItem, key string) string {
	for _, h := range hdrs {
		if !h.Disabled && strings.EqualFold(h.Key, key) {
			return h.Value
		}
	}
	return ""
}

func looksLikeJSON(s string) bool {
	t := strings.TrimSpace(s)
	return (strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}")) ||
		(strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]"))
}

func nonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// parseSimpleYAML 仅用于轻量解析 OpenAPI YAML（支持缩进映射与数组），不引入第三方依赖。
func parseSimpleYAML(text string) map[string]interface{} {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	type frame struct {
		indent    int
		parentObj map[string]interface{}
		parentKey string
		obj       map[string]interface{}
		arr       *[]interface{}
	}
	root := map[string]interface{}{}
	stack := []frame{{indent: -1, obj: root}}

	for _, raw := range lines {
		if strings.TrimSpace(raw) == "" || strings.HasPrefix(strings.TrimSpace(raw), "#") {
			continue
		}
		indent := 0
		for indent < len(raw) && raw[indent] == ' ' {
			indent++
		}
		line := strings.TrimSpace(raw)
		for len(stack) > 1 && indent <= stack[len(stack)-1].indent {
			stack = stack[:len(stack)-1]
		}
		top := &stack[len(stack)-1]
		if strings.HasPrefix(line, "- ") {
			itemStr := strings.TrimSpace(line[2:])
			if top.arr == nil && top.parentObj != nil && top.parentKey != "" {
				s := []interface{}{}
				top.arr = &s
				top.obj = nil
				top.parentObj[top.parentKey] = s
			}
			if top.arr != nil {
				if k, v, ok := strings.Cut(itemStr, ":"); ok {
					m := map[string]interface{}{strings.TrimSpace(k): strings.Trim(strings.TrimSpace(v), `"'`)}
					*top.arr = append(*top.arr, m)
					if top.parentObj != nil && top.parentKey != "" {
						top.parentObj[top.parentKey] = *top.arr
					}
					stack = append(stack, frame{indent: indent, obj: m})
				} else {
					*top.arr = append(*top.arr, strings.Trim(itemStr, `"'`))
					if top.parentObj != nil && top.parentKey != "" {
						top.parentObj[top.parentKey] = *top.arr
					}
				}
			}
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok || top.obj == nil {
			continue
		}
		key := strings.Trim(strings.TrimSpace(k), `"'`)
		val := strings.TrimSpace(v)
		if val == "" {
			childMap := map[string]interface{}{}
			top.obj[key] = childMap
			stack = append(stack, frame{indent: indent, parentObj: top.obj, parentKey: key, obj: childMap})
		} else if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
			inner := strings.TrimSpace(val[1 : len(val)-1])
			var arr []interface{}
			for _, p := range strings.Split(inner, ",") {
				p = strings.Trim(strings.TrimSpace(p), `"'`)
				if p != "" {
					arr = append(arr, p)
				}
			}
			top.obj[key] = arr
		} else {
			top.obj[key] = strings.Trim(val, `"'`)
		}
	}
	return root
}
