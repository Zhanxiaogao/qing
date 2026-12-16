package history

import (
	"os"
	"path/filepath"
	"testing"

	"qing/core/internal/proxy"
)

func TestC06_WebSocketHistoryUpdatesUntilClosed(t *testing.T) {
	st := New(t.TempDir())
	wsLog := filepath.Join(t.TempDir(), "ws.bin")
	if err := os.WriteFile(wsLog, []byte("msg1"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1) 首次保存活跃中的 WS（尚未关闭）
	f1 := &proxy.Flow{
		ID:          "ws-1",
		Method:      "GET",
		Scheme:      "wss",
		Host:        "echo.example",
		Path:        "/socket",
		URL:         "wss://echo.example/socket",
		StatusCode:  101,
		IsWebSocket: true,
		WSClosed:    false,
		TotalSize:   4,
	}
	_, r1, err := st.Save(SaveInput{
		AppRunID:  "run-ws",
		StartedAt: 1000,
		Flows: []FlowInput{{
			Flow:      f1,
			WSLogPath: wsLog,
			WSJSON:    []byte(`{"messages":[{"data":"msg1"}]}`),
		}},
	})
	if err != nil {
		t.Fatalf("first save failed: %v", err)
	}
	if r1.Added != 1 {
		t.Fatalf("expected Added=1, got %+v", r1)
	}

	// 2) 连接继续收发消息，追加 ws.bin 与 ws.json，再次保存应更新而非跳过
	if err := os.WriteFile(wsLog, []byte("msg1msg2"), 0o600); err != nil {
		t.Fatal(err)
	}
	f2 := *f1
	f2.TotalSize = 8
	f2.DurationMs = 1200
	f2.WSClosed = true
	_, r2, err := st.Save(SaveInput{
		AppRunID:  "run-ws",
		StartedAt: 1000,
		Flows: []FlowInput{{
			Flow:      &f2,
			WSLogPath: wsLog,
			WSJSON:    []byte(`{"messages":[{"data":"msg1"},{"data":"msg2"}]}`),
		}},
	})
	if err != nil {
		t.Fatalf("second save failed: %v", err)
	}
	if r2.Updated != 1 || r2.Skipped != 0 {
		t.Fatalf("expected Updated=1 Skipped=0, got %+v", r2)
	}

	// 3) 终态未再变化，第三次保存应跳过
	_, r3, err := st.Save(SaveInput{
		AppRunID:  "run-ws",
		StartedAt: 1000,
		Flows: []FlowInput{{
			Flow:      &f2,
			WSLogPath: wsLog,
			WSJSON:    []byte(`{"messages":[{"data":"msg1"},{"data":"msg2"}]}`),
		}},
	})
	if err != nil {
		t.Fatalf("third save failed: %v", err)
	}
	if r3.Skipped != 1 || r3.Updated != 0 {
		t.Fatalf("expected Skipped=1 Updated=0 after closed, got %+v", r3)
	}
}
