package ai

import "testing"

// 对话历史出厂默认 = 开（键不存在时）；用户显式关掉后必须能关住。
func TestHistoryDefaultsOnWhenKeyAbsent(t *testing.T) {
	dir := t.TempDir()
	s := NewStoreInDir(dir)
	if !s.Snapshot().HistoryEnabled {
		t.Fatal("空目录（新安装）应按默认「开」")
	}
	off := false
	if _, err := s.Update(UpdateInput{HistoryEnabled: &off}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if NewStoreInDir(dir).Snapshot().HistoryEnabled {
		t.Fatal("显式关掉后不应又回到开")
	}
	on := true
	if _, err := s.Update(UpdateInput{HistoryEnabled: &on}); err != nil {
		t.Fatalf("Update2: %v", err)
	}
	if !NewStoreInDir(dir).Snapshot().HistoryEnabled {
		t.Fatal("显式打开后应为开")
	}
}
