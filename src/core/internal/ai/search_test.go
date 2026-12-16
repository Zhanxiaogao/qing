package ai

import (
	"net/url"
	"strings"
	"testing"
)

func TestExpandSearchURL(t *testing.T) {
	if got := expandSearchURL("https://cn.bing.com/search?q={q}", "a b&c"); got != "https://cn.bing.com/search?q="+url.QueryEscape("a b&c") {
		t.Fatalf("模板替换不对: %q", got)
	}
	// 没有 {q} 时补 ?q=
	if got := expandSearchURL("https://x.test/search", "hi"); got != "https://x.test/search?q=hi" {
		t.Fatalf("补 ?q= 不对: %q", got)
	}
	// 已带 ? 时补 &q=
	if got := expandSearchURL("https://x.test/s?lang=zh", "hi"); got != "https://x.test/s?lang=zh&q=hi" {
		t.Fatalf("补 &q= 不对: %q", got)
	}
	if expandSearchURL("  ", "x") != "" {
		t.Fatal("空模板应返回空")
	}
	if DefaultSearchURL == "" || !strings.Contains(DefaultSearchURL, "{q}") {
		t.Fatal("默认搜索地址必须含 {q}")
	}
}

func TestParseBing(t *testing.T) {
	html := `<ol id="b_results">
	  <li class="b_algo"><h2><a href="https://a.com/x">A &amp; Title</a></h2>
	    <div class="b_caption"><p>Snippet one <b>bold</b></p></div></li>
	  <li class="b_algo"><h2><a href="https://b.com/y">B Title</a></h2>
	    <div class="b_caption"><p>Snippet two</p></div></li>
	</ol>`
	hits := parseBing(html, 10)
	if len(hits) != 2 {
		t.Fatalf("Bing 解析到 %d 条: %+v", len(hits), hits)
	}
	if hits[0].link != "https://a.com/x" || hits[0].title != "A & Title" {
		t.Fatalf("第 1 条不对: %+v", hits[0])
	}
	if !strings.Contains(hits[0].snippet, "Snippet one") {
		t.Fatalf("摘要不对: %+v", hits[0])
	}
	if len(parseBing(html, 1)) != 1 {
		t.Fatal("limit 未生效")
	}
}

func TestParseSearchResultsPrefersBingThenGeneric(t *testing.T) {
	// Bing 结构优先
	if hits := parseSearchResults(`<li class="b_algo"><h2><a href="https://b.com">BBBB</a></h2><p>sn</p></li>`, 5); len(hits) != 1 || hits[0].link != "https://b.com" {
		t.Fatalf("未走 Bing 解析: %+v", hits)
	}
	// 未知源 → 通用锚点兜底（跳过搜索引擎自身域名、太短的标题）
	misc := `<html><body>
	  <a href="https://bing.com/">Bing</a>
	  <a href="https://good.example.com/page">这是一个足够长的标题</a>
	  <a href="https://ab">短</a>
	</body></html>`
	hits := parseSearchResults(misc, 5)
	if len(hits) != 1 || hits[0].link != "https://good.example.com/page" {
		t.Fatalf("通用兜底不对: %+v", hits)
	}
}
