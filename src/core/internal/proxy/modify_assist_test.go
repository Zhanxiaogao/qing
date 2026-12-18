package proxy

import (
	"testing"
)

func TestInspectAndPreviewModifySample_FlowRequest(t *testing.T) {
	f := &Flow{
		ID:     "f-1",
		Method: "POST",
		URL:    "https://api.example.com/v1/order?uid=100&env=prod",
		Path:   "/v1/order?uid=100&env=prod",
		ReqHeaders: [][2]string{
			{"Authorization", "Bearer old-token"},
			{"X-Trace", "abc"},
		},
		ReqBody: `{"user":{"vip":false},"items":[{"price":10},{"price":20}]}`,
	}

	ins := InspectModifySample(f, ModifySampleInput{Side: "request"})
	if !ins.OK || ins.DetectedFormat != "flow" || !ins.BodyIsJSON {
		t.Fatalf("InspectModifySample 失败: %+v", ins)
	}
	if len(ins.Query) != 2 || ins.Query[0].Key != "uid" || ins.Query[0].Value != "100" {
		t.Fatalf("Query 解析异常: %+v", ins.Query)
	}
	if len(ins.Headers) != 2 || ins.Headers[0].Key != "Authorization" {
		t.Fatalf("Headers 解析异常: %+v", ins.Headers)
	}
	if len(ins.JSONTree) != 2 {
		t.Fatalf("JSONTree 节点数异常: %+v", ins.JSONTree)
	}

	noCreate := false
	prev := PreviewModifySample(f, ModifySampleInput{Side: "request"}, []ModifyOp{
		{Scope: modScopeQuery, Action: modActSet, Key: "env", Value: "staging"},
		{Scope: modScopeHeader, Action: modActReplace, Key: "authorization", Pattern: "old", Replace: "new"},
		{Scope: modScopeBody, Action: modActJSONSet, Key: "items[*].price", Value: "99", ValueType: modValNumber},
		{Scope: modScopeBody, Action: modActJSONSet, Key: "user.missing", Value: "x", ValueType: modValString, CreateMissing: &noCreate},
	})
	if !prev.OK || !prev.QueryChanged || !prev.HeaderChanged || !prev.BodyChanged {
		t.Fatalf("PreviewModifySample 变更标志异常: %+v", prev)
	}
	if prev.AfterQuery != "uid=100&env=staging" {
		t.Fatalf("AfterQuery = %q", prev.AfterQuery)
	}
	if prev.ChangedCount != 3 {
		t.Fatalf("应命中 3 条（第 4 条 createMissing=false 不命中），实际 %d", prev.ChangedCount)
	}
	if prev.OpHits[3].Changed {
		t.Fatalf("第 4 条不应标记 Changed")
	}
}

func TestInspectModifySample_RawResponse(t *testing.T) {
	raw := "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nX-Env: prod\r\n\r\n{\"code\":0,\"msg\":\"ok\"}"
	ins := InspectModifySample(nil, ModifySampleInput{Side: "response", Raw: raw})
	if !ins.OK || ins.DetectedFormat != "http" || ins.StatusCode != 200 || !ins.BodyIsJSON {
		t.Fatalf("原始 HTTP 响应解析异常: %+v", ins)
	}
	prev := PreviewModifySample(nil, ModifySampleInput{Side: "response", Raw: raw}, []ModifyOp{
		{Scope: modScopeHeader, Action: modActRemove, Key: "x-env"},
		{Scope: modScopeBody, Action: modActJSONSet, Key: "code", Value: "500", ValueType: modValNumber},
	})
	if !prev.HeaderChanged || !prev.BodyChanged || prev.ChangedCount != 2 {
		t.Fatalf("响应试算异常: %+v", prev)
	}
}

func TestInspectAndPreviewModifySample_FormNestedJSON(t *testing.T) {
	formRaw := "app_id=10002&ts=1797578175026&data=%7B%22authCmInfo%22%3A%7B%22brand%22%3A%22kbtc%22%7D%2C%22wayBillDatas%22%3A%5B%7B%22scan_type%22%3A%22%E5%88%B0%E4%BB%B6%22%7D%5D%7D&devDetail=%7B%22brand%22%3A%22Redmi%22%2C%22model%22%3A%2225060RK16C%22%7D"

	ins := InspectModifySample(nil, ModifySampleInput{Side: "request", Raw: formRaw, RawType: "auto"})
	if !ins.OK || ins.DetectedFormat != "form" || !ins.BodyIsForm {
		t.Fatalf("表单内嵌 JSON 粘贴识别失败: %+v", ins)
	}
	if len(ins.FormFields) != 4 {
		t.Fatalf("表单字段数应为 4，实际 %d", len(ins.FormFields))
	}
	if ins.FormFields[0].Key != "app_id" || ins.FormFields[0].IsJSON {
		t.Fatalf("普通字段 app_id 解析异常: %+v", ins.FormFields[0])
	}
	if ins.FormFields[2].Key != "data" || !ins.FormFields[2].IsJSON || len(ins.FormFields[2].JSONTree) == 0 {
		t.Fatalf("内嵌 JSON 字段 data 解析异常: %+v", ins.FormFields[2])
	}
	if ins.FormFields[3].Key != "devDetail" || !ins.FormFields[3].IsJSON || len(ins.FormFields[3].JSONTree) == 0 {
		t.Fatalf("内嵌 JSON 字段 devDetail 解析异常: %+v", ins.FormFields[3])
	}

	prev := PreviewModifySample(nil, ModifySampleInput{Side: "request", Raw: formRaw}, []ModifyOp{
		{Scope: modScopeBody, Action: modActFormSet, Key: "app_id", Value: "99999"},
		{Scope: modScopeBody, Action: modActFormJSONSet, Field: "data", Key: "wayBillDatas[*].scan_type", Value: "签收", ValueType: modValString},
		{Scope: modScopeBody, Action: modActFormJSONRemove, Field: "devDetail", Key: "model"},
	})
	if !prev.OK || !prev.BodyChanged || prev.ChangedCount != 3 || !prev.BeforeBodyIsForm || !prev.AfterBodyIsForm {
		t.Fatalf("表单试算异常: %+v", prev)
	}
	if len(prev.BeforeFormFields) != 4 || len(prev.AfterFormFields) != 4 {
		t.Fatalf("试算前后 FormFields 长度异常: %d / %d", len(prev.BeforeFormFields), len(prev.AfterFormFields))
	}
}
