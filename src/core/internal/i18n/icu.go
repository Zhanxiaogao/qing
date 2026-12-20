package i18n

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// formatICU renders a lightweight ICU MessageFormat subset:
//   - {name} interpolation (missing params stay literal as "{name}")
//   - {count, plural, =0{...} one{...} other{...}} with '#' substitution
//   - {mode, select, a{...} other{...}}
//   - nested blocks inside plural/select branches
func formatICU(locale, msg string, params map[string]any) string {
	if !strings.ContainsRune(msg, '{') {
		return msg
	}
	res, _ := renderICUSeq(locale, msg, 0, false, params, nil)
	return res
}

func skipICUWS(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
		i++
	}
	return i
}

func renderICUSeq(locale, s string, i int, stopAtBrace bool, params map[string]any, pluralNum *string) (string, int) {
	var b strings.Builder
	n := len(s)
	for i < n {
		ch := s[i]
		if ch == '}' {
			if stopAtBrace {
				return b.String(), i
			}
			b.WriteByte(ch)
			i++
			continue
		}
		if ch == '#' && pluralNum != nil {
			b.WriteString(*pluralNum)
			i++
			continue
		}
		if ch == '{' {
			rendered, next := renderICUArg(locale, s, i+1, params, pluralNum)
			b.WriteString(rendered)
			i = next
			continue
		}
		b.WriteByte(ch)
		i++
	}
	return b.String(), i
}

func renderICUArg(locale, s string, i int, params map[string]any, outerPlural *string) (string, int) {
	origStart := i - 1
	n := len(s)
	i = skipICUWS(s, i)
	startName := i
	for i < n && s[i] != ',' && s[i] != '}' {
		i++
	}
	name := strings.TrimSpace(s[startName:i])
	if i >= n {
		return s[origStart:], n
	}
	if s[i] == '}' {
		if params != nil {
			if v, ok := params[name]; ok {
				return fmt.Sprint(v), i + 1
			}
		}
		return "{" + name + "}", i + 1
	}

	// s[i] == ','
	i = skipICUWS(s, i+1)
	startKind := i
	for i < n && s[i] != ',' && s[i] != '}' {
		i++
	}
	kind := strings.TrimSpace(s[startKind:i])
	if i >= n || s[i] != ',' || (kind != "plural" && kind != "select") {
		// Find matching close brace safely
		end := strings.IndexByte(s[i:], '}')
		if end < 0 {
			return s[origStart:], n
		}
		return s[origStart : i+end+1], i + end + 1
	}
	i++ // skip ','

	branches := make(map[string]string, 4)
	for {
		i = skipICUWS(s, i)
		if i >= n {
			return s[origStart:], n
		}
		if s[i] == '}' {
			i++
			break
		}
		startBK := i
		for i < n && s[i] != '{' && s[i] != '}' && s[i] != ' ' && s[i] != '\t' && s[i] != '\r' && s[i] != '\n' {
			i++
		}
		bkey := strings.TrimSpace(s[startBK:i])
		i = skipICUWS(s, i)
		if i >= n || s[i] != '{' {
			return s[origStart:], n
		}
		bStart := i + 1
		depth := 1
		j := bStart
		for j < n && depth > 0 {
			if s[j] == '{' {
				depth++
			} else if s[j] == '}' {
				depth--
			}
			if depth > 0 {
				j++
			}
		}
		if depth != 0 {
			return s[origStart:], n
		}
		branches[bkey] = s[bStart:j]
		i = j + 1
	}

	val, hasVal := params[name]
	if !hasVal {
		if br, ok := branches["other"]; ok {
			out, _ := renderICUSeq(locale, br, 0, false, params, outerPlural)
			return out, i
		}
		return s[origStart:i], i
	}

	if kind == "select" {
		key := fmt.Sprint(val)
		br, ok := branches[key]
		if !ok {
			br = branches["other"]
		}
		out, _ := renderICUSeq(locale, br, 0, false, params, outerPlural)
		return out, i
	}

	// plural
	num, numStr, ok := toPluralNumber(val)
	if !ok {
		br := branches["other"]
		out, _ := renderICUSeq(locale, br, 0, false, params, outerPlural)
		return out, i
	}
	var chosen string
	if math.Trunc(num) == num {
		exactKey := "=" + strconv.FormatInt(int64(num), 10)
		if br, found := branches[exactKey]; found {
			chosen = br
		}
	}
	if chosen == "" {
		cat := pluralCategory(locale, num)
		if br, found := branches[cat]; found {
			chosen = br
		} else {
			chosen = branches["other"]
		}
	}
	out, _ := renderICUSeq(locale, chosen, 0, false, params, &numStr)
	return out, i
}

func toPluralNumber(v any) (float64, string, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), strconv.Itoa(x), true
	case int8:
		return float64(x), strconv.FormatInt(int64(x), 10), true
	case int16:
		return float64(x), strconv.FormatInt(int64(x), 10), true
	case int32:
		return float64(x), strconv.FormatInt(int64(x), 10), true
	case int64:
		return float64(x), strconv.FormatInt(x, 10), true
	case uint:
		return float64(x), strconv.FormatUint(uint64(x), 10), true
	case uint64:
		return float64(x), strconv.FormatUint(x, 10), true
	case float32:
		return float64(x), strconv.FormatFloat(float64(x), 'f', -1, 32), true
	case float64:
		return x, strconv.FormatFloat(x, 'f', -1, 64), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return 0, "", false
		}
		return f, strings.TrimSpace(x), true
	default:
		return 0, "", false
	}
}

func pluralCategory(locale string, n float64) string {
	loc := strings.ToLower(NormalizeLocale(locale))
	switch {
	case strings.HasPrefix(loc, "zh"), strings.HasPrefix(loc, "ja"), strings.HasPrefix(loc, "ko"):
		return "other"
	default:
		if n == 1 {
			return "one"
		}
		return "other"
	}
}
