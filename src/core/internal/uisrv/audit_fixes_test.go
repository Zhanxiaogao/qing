package uisrv

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"qing/core/internal/certmgr"
	"qing/core/internal/history"
	"qing/core/internal/proxy"
	"testing"
)

func TestAuditFix_IncognitoFlowsExcludedAfterTurningOff(t *testing.T) {
	tmp := t.TempDir()
	cm, err := certmgr.NewManager(filepath.Join(tmp, "certs"))
	if err != nil {
		t.Fatal(err)
	}
	ps := proxy.New("127.0.0.1:0", cm)
	us := &Server{
		srv:  ps,
		hist: history.New(filepath.Join(tmp, "history")),
	}

	// 开启无痕并抓到一条会话，随后关闭无痕再触发历史保存
	us.cfg.Incognito = true
	ps.SetIncognito(true)
	incID := ps.OnTunnelOpen("127.0.0.1:49999", "secret.example:443")

	us.cfg.Incognito = false
	ps.SetIncognito(false)
	normID := ps.OnTunnelOpen("127.0.0.1:49999", "public.example:443")

	// 1. 仅传无痕会话 ID → 不得创建空批次或保存
	body1, _ := json.Marshal(historySaveReq{
		AppRunID: "run-inc-test",
		Reason:   "auto",
		IDs:      []string{incID},
	})
	rec1 := httptest.NewRecorder()
	us.handleHistorySave(rec1, httptest.NewRequest(http.MethodPost, "/api/history/save", bytes.NewReader(body1)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", rec1.Code)
	}
	if batches, _ := us.hist.List(); len(batches) != 0 {
		t.Fatalf("incognito-only save should not create any batch, got %d", len(batches))
	}

	// 2. 同时传无痕会话和正常会话 → 只落盘正常会话
	body2, _ := json.Marshal(historySaveReq{
		AppRunID: "run-inc-test",
		Reason:   "auto",
		IDs:      []string{incID, normID},
	})
	rec2 := httptest.NewRecorder()
	us.handleHistorySave(rec2, httptest.NewRequest(http.MethodPost, "/api/history/save", bytes.NewReader(body2)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", rec2.Code)
	}
	b, err := us.hist.Batch("run-inc-test")
	if err != nil || b == nil {
		t.Fatalf("expected batch run-inc-test, err=%v", err)
	}
	if len(b.Flows) != 1 || b.Flows[0].ID != normID {
		t.Fatalf("expected only normal flow archived, got %+v", b.Flows)
	}

	// 3. 服务端退出兜底 FlushHistoryNow 同样跳过无痕会话
	if _, err := us.FlushHistoryNow("exit"); err != nil {
		t.Fatalf("FlushHistoryNow err: %v", err)
	}
	b2, err := us.hist.Batch("run-inc-test")
	if err != nil || len(b2.Flows) != 1 || b2.Flows[0].ID != normID {
		t.Fatalf("FlushHistoryNow must not archive incognito flow, got %+v", b2.Flows)
	}
}

func TestAuditFix_PersistFailureReturns500AndKeepsMemoryUnchanged(t *testing.T) {
	tmp := t.TempDir()
	certDir := filepath.Join(tmp, "certs")
	cm, err := certmgr.NewManager(certDir)
	if err != nil {
		t.Fatal(err)
	}
	ps := proxy.New("127.0.0.1:0", cm)
	us := &Server{srv: ps}

	// 预先存入一条有效规则与断点
	origRule := &proxy.Rule{ID: "r-orig", Enabled: true, Kind: "response", Type: "replaceResponse", URLPattern: "orig.test"}
	if err := ps.SetRulesE([]*proxy.Rule{origRule}); err != nil {
		t.Fatalf("initial SetRulesE failed: %v", err)
	}
	origBP := &proxy.BreakpointStore{
		Enabled: true,
		Items:   []*proxy.Breakpoint{{ID: "bp-orig", Enabled: true, URLPattern: "orig.test", OnRequest: true}},
	}
	if err := ps.SetBreakpointsE(origBP); err != nil {
		t.Fatalf("initial SetBreakpointsE failed: %v", err)
	}

	// 将 rules.json 和 breakpoints.json 替换为目录制造原子替换写入失败
	_ = os.Remove(filepath.Join(certDir, "rules.json"))
	if err := os.Mkdir(filepath.Join(certDir, "rules.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(certDir, "breakpoints.json"))
	if err := os.Mkdir(filepath.Join(certDir, "breakpoints.json"), 0o755); err != nil {
		t.Fatal(err)
	}

	// PUT /api/rules 应返回 500 且保留内存中的原规则
	newRulesJSON := `[{"id":"r-new","enabled":true,"kind":"response","type":"replaceResponse","urlPattern":"new.test"}]`
	recR := httptest.NewRecorder()
	us.handleRules(recR, httptest.NewRequest(http.MethodPut, "/api/rules", bytes.NewBufferString(newRulesJSON)))
	if recR.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on rules persist failure, got %d (%s)", recR.Code, recR.Body.String())
	}
	gotRules := ps.Rules()
	if len(gotRules) != 1 || gotRules[0].ID != "r-orig" {
		t.Fatalf("memory rules must stay unchanged on persist error, got %+v", gotRules)
	}

	// PUT /api/breakpoints 应返回 500 且保留内存中的原断点
	newBPJSON := `{"enabled":true,"items":[{"id":"bp-new","enabled":true,"urlPattern":"new.test","onRequest":true}]}`
	recB := httptest.NewRecorder()
	us.handleBreakpoints(recB, httptest.NewRequest(http.MethodPut, "/api/breakpoints", bytes.NewBufferString(newBPJSON)))
	if recB.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on breakpoints persist failure, got %d (%s)", recB.Code, recB.Body.String())
	}
	gotBP := ps.Breakpoints()
	if len(gotBP.Items) != 1 || gotBP.Items[0].ID != "bp-orig" {
		t.Fatalf("memory breakpoints must stay unchanged on persist error, got %+v", gotBP.Items)
	}
}
