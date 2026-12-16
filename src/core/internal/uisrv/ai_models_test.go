package uisrv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// ：模型按「接入点 × 模型」组织（D2）。
// 覆盖：清单增删（去重 / 默认不可删 / 未知接入点）、chat 的本轮 model 覆盖、历史单条删除。

func aiTestConfigJSON(t *testing.T, s *Server, body string) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config", strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("配置失败: %d %s", rec.Code, rec.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析配置响应: %v", err)
	}
	return got
}

func aiProfileModels(t *testing.T, s *Server) (string, []string) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodGet, "/api/ai/config", nil))
	if rec.Code != 200 {
		t.Fatalf("GET config = %d", rec.Code)
	}
	var got struct {
		Config struct {
			Profiles []struct {
				ID     string   `json:"id"`
				Model  string   `json:"model"`
				Models []string `json:"models"`
			} `json:"profiles"`
		} `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析: %v", err)
	}
	if len(got.Config.Profiles) != 1 {
		t.Fatalf("profile 数 = %d", len(got.Config.Profiles))
	}
	return got.Config.Profiles[0].Model, got.Config.Profiles[0].Models
}

func aiUpdateModels(t *testing.T, s *Server, body string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.handleAIProfileModels(rec, httptest.NewRequest(http.MethodPost, "/api/ai/profile/models", strings.NewReader(body)))
	return rec.Code, rec.Body.String()
}

func TestAIProfileModelsCRUD(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	aiTestConfigJSON(t, s, `{"profiles":[{"id":"p1","name":"t","baseUrl":"https://x/v1","model":"m1","apiKey":"k"}],"activeProfile":"p1"}`)

	def, list := aiProfileModels(t, s)
	if def != "m1" || strings.Join(list, ",") != "m1" {
		t.Fatalf("初始 model/models = %q / %v", def, list)
	}

	// 追加：trim + 去重（保序），默认模型仍排第一。
	code, body := aiUpdateModels(t, s, `{"profileId":"p1","add":[" m2 ","m3","m2"]}`)
	if code != 200 {
		t.Fatalf("追加失败: %d %s", code, body)
	}
	def, list = aiProfileModels(t, s)
	if def != "m1" || strings.Join(list, ",") != "m1,m2,m3" {
		t.Fatalf("追加后 model/models = %q / %v", def, list)
	}

	// 默认模型不可删。
	code, body = aiUpdateModels(t, s, `{"profileId":"p1","remove":["m1"]}`)
	if code != 400 || !strings.Contains(body, "默认模型不能删除") {
		t.Fatalf("删默认模型应 400，得到 %d %s", code, body)
	}

	// 删非默认模型。
	code, body = aiUpdateModels(t, s, `{"profileId":"p1","remove":["m2"]}`)
	if code != 200 {
		t.Fatalf("删除失败: %d %s", code, body)
	}
	_, list = aiProfileModels(t, s)
	if strings.Join(list, ",") != "m1,m3" {
		t.Fatalf("删除后 models = %v", list)
	}

	// 不存在的接入点 / 空 profileId。
	if code, _ := aiUpdateModels(t, s, `{"profileId":"nope","add":["x"]}`); code != 400 {
		t.Fatalf("未知 profile 应 400，得到 %d", code)
	}
	if code, _ := aiUpdateModels(t, s, `{"profileId":"","add":["x"]}`); code != 400 {
		t.Fatalf("空 profileId 应 400，得到 %d", code)
	}

	// 磁盘上真的落了清单。
	rawb, err := os.ReadFile(s.aiStore.Path())
	if err != nil {
		t.Fatalf("读 ai.json: %v", err)
	}
	raw := string(rawb)
	if !strings.Contains(raw, `"models"`) || !strings.Contains(raw, `"m3"`) {
		t.Fatalf("ai.json 里没有模型清单: %s", raw)
	}
}

func TestAIProfileFirstModelBecomesDefault(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	aiTestConfigJSON(t, s, `{"profiles":[{"id":"p1","name":"t","baseUrl":"https://x/v1","apiKey":"k"}]}`)
	code, body := aiUpdateModels(t, s, `{"profileId":"p1","add":["only-model"]}`)
	if code != 200 {
		t.Fatalf("追加失败: %d %s", code, body)
	}
	def, list := aiProfileModels(t, s)
	if def != "only-model" || strings.Join(list, ",") != "only-model" {
		t.Fatalf("首个模型应成为默认: %q / %v", def, list)
	}
}

func TestAIChatModelOverride(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	var raws []string
	model := captureRawModel(t, &raws)
	defer model.Close()
	aiTestConfigJSON(t, s, `{"profiles":[{"id":"p1","name":"t","baseUrl":`+jsonStr(model.URL)+`,"model":"m1","apiKey":"k"}],"activeProfile":"p1"}`)

	rec := httptest.NewRecorder()
	s.handleAIChat(rec, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
		strings.NewReader(`{"conversationId":"c1","message":"hi","profileId":"p1","model":"m2","permission":"readonly"}`)))
	if rec.Code != 200 {
		t.Fatalf("带 model 的 chat = %d: %s", rec.Code, rec.Body.String())
	}
	if len(raws) != 1 || !strings.Contains(raws[0], `"model":"m2"`) {
		t.Fatalf("上游应收到 m2: %v", raws)
	}

	// 不带 model ⇒ 回到 profile 默认值；且 profile 未被改写。
	rec2 := httptest.NewRecorder()
	s.handleAIChat(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
		strings.NewReader(`{"conversationId":"c2","message":"hi","profileId":"p1","permission":"readonly"}`)))
	if rec2.Code != 200 {
		t.Fatalf("不带 model 的 chat = %d: %s", rec2.Code, rec2.Body.String())
	}
	if len(raws) != 2 || !strings.Contains(raws[1], `"model":"m1"`) {
		t.Fatalf("上游应回到 m1: %v", raws)
	}
	if def, _ := aiProfileModels(t, s); def != "m1" {
		t.Fatalf("profile 的默认模型被改写成 %q", def)
	}
}

func TestAIChatModelOverrideWithEmptyDefault(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	var raws []string
	model := captureRawModel(t, &raws)
	defer model.Close()
	aiTestConfigJSON(t, s, `{"profiles":[{"id":"p1","name":"t","baseUrl":`+jsonStr(model.URL)+`,"models":["mx"],"apiKey":"k"}],"activeProfile":"p1"}`)

	// 没有默认模型时，不带 model 应明确报错（而不是发出空模型名）。
	rec := httptest.NewRecorder()
	s.handleAIChat(rec, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
		strings.NewReader(`{"conversationId":"c1","message":"hi","profileId":"p1","permission":"readonly"}`)))
	if rec.Code != 400 {
		t.Fatalf("缺模型应 400，得到 %d", rec.Code)
	}

	rec2 := httptest.NewRecorder()
	s.handleAIChat(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
		strings.NewReader(`{"conversationId":"c2","message":"hi","profileId":"p1","model":"mx","permission":"readonly"}`)))
	if rec2.Code != 200 {
		t.Fatalf("指定模型后应可用，得到 %d: %s", rec2.Code, rec2.Body.String())
	}
	if len(raws) != 1 || !strings.Contains(raws[0], `"model":"mx"`) {
		t.Fatalf("上游应收到 mx: %v", raws)
	}
}

func TestAISettingZeroRestoresDefault(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	aiTestConfigJSON(t, s, `{"maxSteps":0,"tokenBudget":0,"toolOutputLimit":0}`)
	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodGet, "/api/ai/config", nil))
	var got struct {
		Config struct {
			MaxSteps        int `json:"maxSteps"`
			TokenBudget     int `json:"tokenBudget"`
			ToolOutputLimit int `json:"toolOutputLimit"`
		} `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析: %v", err)
	}
	if got.Config.MaxSteps != 30 || got.Config.TokenBudget != 128000 || got.Config.ToolOutputLimit != 65536 {
		t.Fatalf("0 应回到默认：%+v", got.Config)
	}
}

func TestAITaskModelOverride(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	var raws []string
	model := captureRawModel(t, &raws)
	defer model.Close()
	aiTestConfigJSON(t, s, `{"profiles":[{"id":"p1","name":"t","baseUrl":`+jsonStr(model.URL)+`,"model":"m1","apiKey":"k"}],"activeProfile":"p1"}`)
	aiTestConfigJSON(t, s, `{"tasks":[{"id":"t1","name":"n","prompt":"p","profileId":"p1","model":"m2","dailyAt":"23:59","enabled":true}]}`)

	rec := httptest.NewRecorder()
	s.handleAITaskRun(rec, httptest.NewRequest(http.MethodPost, "/api/ai/tasks/run", strings.NewReader(`{"id":"t1"}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("立即运行 = %d: %s", rec.Code, rec.Body.String())
	}
	if len(raws) != 1 || !strings.Contains(raws[0], `"model":"m2"`) {
		t.Fatalf("定时任务应使用指定模型 m2: %v", raws)
	}
	// 任务模型只覆盖这一次，不改 profile 默认值。
	if def, _ := aiProfileModels(t, s); def != "m1" {
		t.Fatalf("profile 默认模型被改写为 %q", def)
	}
}

func TestAIHistoryDeleteOne(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	s.appendAIHistory(aiHistoryRecord{TS: "t1", Question: "q1", Answer: "a1"})
	s.appendAIHistory(aiHistoryRecord{TS: "t2", Question: "q2", Answer: "a2"})
	day := time.Now().Format("2006-01-02")

	recs := s.readAIHistory(day, 0)
	if len(recs) != 2 || recs[0].ID == "" || recs[1].ID == "" {
		t.Fatalf("应写入两条带 id 的记录: %+v", recs)
	}
	if recs[0].ID == recs[1].ID {
		t.Fatal("两条记录的 id 重复")
	}

	rec := httptest.NewRecorder()
	s.handleAIHistory(rec, httptest.NewRequest(http.MethodDelete,
		"/api/ai/history?date="+day+"&id="+recs[0].ID, nil))
	if rec.Code != 200 {
		t.Fatalf("删除单条 = %d: %s", rec.Code, rec.Body.String())
	}
	left := s.readAIHistory(day, 0)
	if len(left) != 1 || left[0].ID != recs[1].ID {
		t.Fatalf("应只剩第二条: %+v", left)
	}

	// 重复删除 ⇒ 404。
	rec2 := httptest.NewRecorder()
	s.handleAIHistory(rec2, httptest.NewRequest(http.MethodDelete,
		"/api/ai/history?date="+day+"&id="+recs[0].ID, nil))
	if rec2.Code != 404 {
		t.Fatalf("重复删除应 404，得到 %d", rec2.Code)
	}

	// 删光 ⇒ 文件移除，日期列表不再包含当天。
	rec3 := httptest.NewRecorder()
	s.handleAIHistory(rec3, httptest.NewRequest(http.MethodDelete,
		"/api/ai/history?date="+day+"&id="+recs[1].ID, nil))
	if rec3.Code != 200 {
		t.Fatalf("删最后一条 = %d", rec3.Code)
	}
	for _, d := range s.aiHistoryDates() {
		if d == day {
			t.Fatal("删空后仍列出该日期")
		}
	}
}
