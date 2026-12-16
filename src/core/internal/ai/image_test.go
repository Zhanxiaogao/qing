package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// 1x1 PNG（67 字节）
const tinyPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

func imgRef() ImageRef { return ImageRef{MIME: "image/png", DataBase64: tinyPNG, Hash: "abc"} }

// 「只发该轮」：只有**最后一条 user** 带 image_url parts；更早的 user 退化成 `[图片]`。
func TestWireMessagesOnlyLastUserKeepsImages(t *testing.T) {
	msgs := []Message{
		{Role: RoleSystem, Content: "sys"},
		{Role: RoleUser, Content: "第一轮", Images: []ImageRef{imgRef()}},
		{Role: RoleAssistant, Content: "好"},
		{Role: RoleUser, Content: "第二轮", Images: []ImageRef{imgRef()}},
	}
	wire := WireMessages(msgs)
	if len(wire) != 4 {
		t.Fatalf("消息数不对: %d", len(wire))
	}
	raw, _ := json.Marshal(wire)
	s := string(raw)
	// 有 parts + data URL
	parts, ok := wire[3]["content"].([]any)
	if !ok || len(parts) != 2 {
		t.Fatalf("最后一条 user 应是 text+image 两段: %+v", wire[3]["content"])
	}
	if !strings.Contains(s, "data:image/png;base64,") {
		t.Fatal("缺少 data URL")
	}
	// 退化成字符串 + 占位
	first, ok := wire[1]["content"].(string)
	if !ok || !strings.Contains(first, "[图片]") {
		t.Fatalf("较早的 user 应退化成占位字符串: %+v", wire[1]["content"])
	}
	// 纯文本消息仍是字符串（兼容各家）
	if _, ok := wire[2]["content"].(string); !ok {
		t.Fatal("无图消息的 content 应仍是字符串")
	}
	// 同一份 base64 不应出现两次（只发该轮的直接证据）
	if n := strings.Count(s, tinyPNG); n != 1 {
		t.Fatalf("base64 出现了 %d 次（应只 1 次）", n)
	}
}

func TestStripImages(t *testing.T) {
	msgs := []Message{{Role: RoleUser, Content: "看图", Images: []ImageRef{imgRef()}}}
	out := StripImages(msgs)
	if len(out[0].Images) != 0 {
		t.Fatal("base64 未被清掉")
	}
	if !strings.Contains(out[0].Content, "[图片]") {
		t.Fatalf("缺少占位: %q", out[0].Content)
	}
	// 重复清不应叠加占位
	again := StripImages(out)
	if strings.Count(again[0].Content, "[图片]") != 1 {
		t.Fatalf("占位被叠加: %q", again[0].Content)
	}
	// 纯文字消息原样返回
	plain := StripImages([]Message{{Role: RoleUser, Content: "x"}})
	if plain[0].Content != "x" {
		t.Fatalf("纯文字被改了: %q", plain[0].Content)
	}
}

func TestValidateImages(t *testing.T) {
	if err := ValidateImages(nil); err != nil {
		t.Fatalf("空列表应通过: %v", err)
	}
	if err := ValidateImages([]ImageRef{imgRef()}); err != nil {
		t.Fatalf("正常图片应通过: %v", err)
	}
	// 数量超限
	many := make([]ImageRef, MaxImagesPerTurn+1)
	for i := range many {
		many[i] = imgRef()
	}
	if err := ValidateImages(many); err == nil {
		t.Fatal("超数量应报错")
	}
	// 类型不支持
	if err := ValidateImages([]ImageRef{{MIME: "image/svg+xml", DataBase64: tinyPNG}}); err == nil {
		t.Fatal("svg 应被拒")
	}
	if err := ValidateImages([]ImageRef{{MIME: "text/plain", DataBase64: tinyPNG}}); err == nil {
		t.Fatal("非图片应被拒")
	}
	// 无数据
	if err := ValidateImages([]ImageRef{{MIME: "image/png"}}); err == nil {
		t.Fatal("空数据应被拒")
	}
	// 超大（用 8MB 的 base64 字符串模拟）
	big := make([]byte, 8<<20)
	for i := range big {
		big[i] = 'A'
	}
	if err := ValidateImages([]ImageRef{{MIME: "image/png", DataBase64: string(big)}}); err == nil {
		t.Fatal("超单张上限应报错")
	}
}

// 端到端：带图 → provider 收到 parts；历史记下文件名；纯文本轮不带 base64。
func TestStreamChatWithImages(t *testing.T) {
	srv := newSeqServer(t, []string{sseText("ok")}, nil)
	defer srv.Close()
	var gotBody map[string]any
	c := NewClientWith(srv.Client())
	_, err := c.StreamChat(context.Background(), Profile{BaseURL: srv.URL, Model: "m"}, "",
		ChatRequest{Messages: []Message{
			{Role: RoleSystem, Content: "s"},
			{Role: RoleUser, Content: "看图", Images: []ImageRef{imgRef()}},
		}}, nil)
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	gotBody = srv.request(0)
	msgs, _ := gotBody["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages 数不对: %d", len(msgs))
	}
	parts, ok := msgs[1].(map[string]any)["content"].([]any)
	if !ok || len(parts) != 2 {
		t.Fatalf("线上 content 应为 parts 数组: %+v", msgs[1])
	}
	if parts[1].(map[string]any)["type"] != "image_url" {
		t.Fatalf("第二段应是 image_url: %+v", parts[1])
	}
}
