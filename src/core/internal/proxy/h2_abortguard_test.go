package proxy

// ：h2 断点中止的「哨兵穿透」测试。
//
// 背景（本轮自检抓到的真缺陷）：
// serveH2Tunnel 的 handler 有一层 defer recover，原本把**任何** panic 都转成
// http.Error(w, "Bad Gateway", 502)。断点中止改成 panic(http.ErrAbortHandler) 之后，
// 这一层会把哨兵吞掉 ⇒ 中止又变回「回 502」，本轮改动在 h2 上完全失效。
//
// 这条测试直接复刻那层 recover 的逻辑，钉住「ErrAbortHandler 必须原样再抛」。
// 它不依赖真实 h2 连接，纯逻辑验证，跑得飞快。

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
)

// h2PanicGuard 复刻 serveH2Tunnel 里那段 recover 的核心判定。
// 返回 (重新抛出的值, 是否写入了 502)。
func h2PanicGuard(rec any) (rethrown any, wrote502 bool) {
	if rec == nil {
		return nil, false
	}
	if rec == http.ErrAbortHandler {
		return rec, false // 哨兵：原样再抛，交给标准库发 RST_STREAM
	}
	return nil, true // 其它 panic：吞掉并回 502
}

// 断点中止的哨兵必须原样穿透，不能变成 502。
func TestH2PanicGuard_AbortHandlerPassesThrough(t *testing.T) {
	re, wrote502 := h2PanicGuard(http.ErrAbortHandler)
	if wrote502 {
		t.Fatal("ErrAbortHandler 被吞成 502 —— 断点中止在 h2 上会退化成回 502")
	}
	if !errors.Is(re.(error), http.ErrAbortHandler) {
		t.Fatalf("重新抛出的值应是 ErrAbortHandler，实际 %v", re)
	}
}

// 其它 panic 仍要兜住（不能让一条流炸掉整条 h2 连接）。
func TestH2PanicGuard_OtherPanicStillCaught(t *testing.T) {
	re, wrote502 := h2PanicGuard(errors.New("boom"))
	if !wrote502 {
		t.Fatal("普通 panic 应被兜住并回 502")
	}
	if re != nil {
		t.Fatalf("普通 panic 不应重新抛出，实际 %v", re)
	}
}

// nil（无 panic）什么都不做。
func TestH2PanicGuard_NoPanic(t *testing.T) {
	re, wrote502 := h2PanicGuard(nil)
	if re != nil || wrote502 {
		t.Fatalf("无 panic 时不应有任何动作，实际 re=%v wrote502=%v", re, wrote502)
	}
}

// 源码层面的守门：serveH2Tunnel 的 recover 必须显式识别 ErrAbortHandler。
// 为什么还要这条：上面三条测的是「逻辑副本」，若有人把源码改回去、副本没改，
// 逻辑测试仍绿。这条直接扫源码，保证实现与测试说的是同一件事。
func TestServeH2TunnelRecoverRecognizesAbortHandler(t *testing.T) {
	b, err := os.ReadFile(srcFilePath("h2.go"))
	if err != nil {
		t.Fatalf("读 h2.go 失败: %v", err)
	}
	src := string(b)
	for _, want := range []string{"rec := recover()", "http.ErrAbortHandler", "panic(rec)"} {
		if !strings.Contains(src, want) {
			t.Fatalf("h2.go 缺少 %q —— recover 未正确识别并重抛 ErrAbortHandler，"+
				"断点中止会退化成 502", want)
		}
	}
}
