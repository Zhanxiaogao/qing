package uisrv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"qing/core/internal/ai"
)

func TestAIHistoryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)
	day := time.Now().Format("2006-01-02")

	s.appendAIHistory(aiHistoryRecord{TS: "t1", ConversationID: "c1", Question: "q1", Answer: "a1", Tools: 2})
	s.appendAIHistory(aiHistoryRecord{TS: "t2", ConversationID: "c1", Question: "q2", Answer: "a2"})

	rec := httptest.NewRecorder()
	s.handleAIHistory(rec, httptest.NewRequest(http.MethodGet, "/api/ai/history?date="+day, nil))
	if rec.Code != 200 {
		t.Fatalf("GET 状态码 = %d", rec.Code)
	}
	var got struct {
		Dates   []string          `json:"dates"`
		Records []aiHistoryRecord `json:"records"`
		Enabled bool              `json:"enabled"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析: %v", err)
	}
	if len(got.Records) != 2 || got.Records[0].Question != "q1" || got.Records[1].Answer != "a2" {
		t.Fatalf("记录不对: %+v", got.Records)
	}
	if len(got.Dates) == 0 || got.Dates[0] != day {
		t.Fatalf("日期列表不对: %v", got.Dates)
	}
	if !got.Enabled {
		t.Fatal("出厂默认 historyEnabled 应为 true")
	}

	// 删除当天
	rec2 := httptest.NewRecorder()
	s.handleAIHistory(rec2, httptest.NewRequest(http.MethodDelete, "/api/ai/history?date="+day, nil))
	if rec2.Code != 200 {
		t.Fatalf("DELETE 状态码 = %d", rec2.Code)
	}
	rec3 := httptest.NewRecorder()
	s.handleAIHistory(rec3, httptest.NewRequest(http.MethodGet, "/api/ai/history?date="+day, nil))
	if !strings.Contains(rec3.Body.String(), `"records":[]`) {
		t.Fatalf("删除后应为空: %s", rec3.Body.String())
	}
}

func TestAIHistoryFromMessages(t *testing.T) {
	msgs := []ai.Message{
		{Role: ai.RoleAssistant, ToolCalls: []ai.ToolCall{{ID: "1"}, {ID: "2"}}},
		{Role: ai.RoleTool, Content: "tool out"},
		{Role: ai.RoleAssistant, Content: "最终回答"},
	}
	answer, tools := aiHistoryFromMessages(msgs)
	if answer != "最终回答" || tools != 2 {
		t.Fatalf("解析不对: answer=%q tools=%d", answer, tools)
	}
}
