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
