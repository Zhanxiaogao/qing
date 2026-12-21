package proxy

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

const testSampleProto = `
syntax = "proto3";
package test.v1;

import "google/protobuf/timestamp.proto";

enum Role {
  ROLE_UNSPECIFIED = 0;
  ROLE_ADMIN = 1;
}

message Node {
  string name = 1;
  Node next = 2;
}

message EchoRequest {
  string message = 1;
  int32 count = 2;
  Role role = 3;
  map<string, string> tags = 4;
  repeated string items = 5;
  oneof payload {
    string text = 6;
    int64 num = 7;
  }
  google.protobuf.Timestamp at = 8;
  Node root = 9;
}

message EchoResponse {
  string reply = 1;
}

service EchoService {
  rpc Unary(EchoRequest) returns (EchoResponse);
  rpc ServerStream(EchoRequest) returns (stream EchoResponse);
  rpc ClientStream(stream EchoRequest) returns (EchoResponse);
  rpc Bidi(stream EchoRequest) returns (stream EchoResponse);
}
`

func TestProtoEncodeDecodeRoundTripAllFormats(t *testing.T) {
	reg := NewProtoRegistry()
	st := reg.Load(ProtoSchemaConfig{
		Inline: []InlineProto{{Name: "echo.proto", Content: testSampleProto}},
	})
	if len(st.Errors) > 0 {
		t.Fatalf("unexpected compile errors: %v", st.Errors)
	}
	inputJSON := `{"message":"hello","count":3,"role":"ROLE_ADMIN","tags":{"k":"v"},"items":["a","b"],"text":"hi"}`
	cases := []struct {
		format string
		enc    string
	}{
		{"raw", ""},
		{"grpc", ""},
		{"grpc", "gzip"},
		{"grpc-web", ""},
		{"grpc-web", "gzip"},
		{"grpc-web-text", ""},
		{"grpc-web-text", "gzip"},
	}
	for _, tc := range cases {
		t.Run(tc.format+"/"+tc.enc, func(t *testing.T) {
			encoded, err := reg.EncodePayload("test.v1.EchoRequest", inputJSON, tc.format, tc.enc)
			if err != nil {
				t.Fatalf("EncodePayload failed: %v", err)
			}
			decoded, err := reg.DecodeWireWithFormat(encoded, tc.format, tc.enc, "api.test", "/test.v1.EchoService/Unary", "req", "")
			if err != nil {
				t.Fatalf("DecodeWireWithFormat failed: %v", err)
			}
			if len(decoded.Frames) != 1 || !decoded.Frames[0].SchemaMatched {
				t.Fatalf("expected 1 schema-matched frame, got %+v", decoded.Frames)
			}
			jb, _ := json.Marshal(decoded.Frames[0].JSON)
			if !strings.Contains(string(jb), `"hello"`) || !strings.Contains(string(jb), `"ROLE_ADMIN"`) {
				t.Fatalf("decoded JSON missing expected fields: %s", string(jb))
			}
		})
	}
}

func TestProtoDescribeTreeAndSampleJSON(t *testing.T) {
	reg := NewProtoRegistry()
	st := reg.Load(ProtoSchemaConfig{
		Inline: []InlineProto{{Name: "echo.proto", Content: testSampleProto}},
	})
	if len(st.Errors) > 0 {
		t.Fatalf("compile errors: %v", st.Errors)
	}
	tree := reg.DescribeTree()
	if len(tree.Services) != 1 || tree.Services[0].FullName != "test.v1.EchoService" {
		t.Fatalf("unexpected services: %+v", tree.Services)
	}
	callTypes := map[string]string{}
	for _, m := range tree.Services[0].Methods {
		callTypes[m.Method] = m.CallType
	}
	if callTypes["Unary"] != "unary" || callTypes["ServerStream"] != "server_stream" ||
		callTypes["ClientStream"] != "client_stream" || callTypes["Bidi"] != "bidi_stream" {
		t.Fatalf("unexpected call types: %+v", callTypes)
	}
	sample, err := reg.SampleJSON("test.v1.EchoRequest")
	if err != nil {
		t.Fatalf("SampleJSON failed: %v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(sample), &obj); err != nil {
		t.Fatalf("SampleJSON invalid JSON: %v\n%s", err, sample)
	}
	if obj["role"] != "ROLE_UNSPECIFIED" {
		t.Fatalf("expected enum default ROLE_UNSPECIFIED, got %v", obj["role"])
	}
}

func TestProtoReflectionMergePriority(t *testing.T) {
	reg := NewProtoRegistry()
	reg.Load(ProtoSchemaConfig{
		Inline: []InlineProto{{Name: "local.proto", Content: `
syntax = "proto3";
package dup;
message Item { string local_field = 1; }
`}},
	})
	reflFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("refl.proto"),
		Package: proto.String("dup"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("Item"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("remote_field"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{
				Name: proto.String("OnlyRemote"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("id"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()},
				},
			},
		},
	}
	st := reg.SetReflectionFiles(map[string][]*descriptorpb.FileDescriptorProto{
		"127.0.0.1:50051": {reflFile},
	})
	if len(st.Errors) > 0 {
		t.Fatalf("unexpected errors: %v", st.Errors)
	}
	mdLocal, _ := reg.MessageDescriptor("dup.Item")
	if mdLocal == nil || mdLocal.Fields().ByName("local_field") == nil {
		t.Fatalf("local definition must take priority over reflection")
	}
	mdRemote, ok := reg.MessageDescriptor("dup.OnlyRemote")
	if !ok || mdRemote == nil {
		t.Fatalf("expected reflection-only message to be merged")
	}
}

func TestFlowSummaryGRPCFields(t *testing.T) {
	f := &Flow{
		ReqHeaders:   [][2]string{{"Content-Type", "application/grpc+proto"}},
		RespHeaders:  [][2]string{{"Content-Type", "application/grpc"}},
		RespTrailers: [][2]string{{"grpc-status", "3"}, {"grpc-message", "bad%20input"}},
	}
	sm := f.Summary()
	if !sm.IsGRPC {
		t.Fatalf("expected IsGRPC=true")
	}
	if sm.GRPCStatus != "3" || sm.GRPCMessage != "bad input" {
		t.Fatalf("unexpected grpc status/msg: %q / %q", sm.GRPCStatus, sm.GRPCMessage)
	}
	if bytes.Contains([]byte(GRPCStatusName("3")), []byte("INVALID_ARGUMENT")) == false {
		t.Fatalf("GRPCStatusName(3) mismatch: %s", GRPCStatusName("3"))
	}
}

func makeTestDescriptorSetBytes(t *testing.T, pkg, msgName, fieldName string) []byte {
	t.Helper()
	fds := &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{
			{
				Name:    proto.String(pkg + ".proto"),
				Package: proto.String(pkg),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{
						Name: proto.String(msgName),
						Field: []*descriptorpb.FieldDescriptorProto{
							{
								Name:   proto.String(fieldName),
								Number: proto.Int32(1),
								Label:  descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
								Type:   descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
							},
						},
					},
				},
			},
		},
	}
	raw, err := proto.Marshal(fds)
	if err != nil {
		t.Fatalf("marshal FileDescriptorSet: %v", err)
	}
	return raw
}

func TestProtoDescriptorSetLoadingAndPriority(t *testing.T) {
	dir := t.TempDir()
	diskPath := filepath.Join(dir, "orders.binpb")
	if err := os.WriteFile(diskPath, makeTestDescriptorSetBytes(t, "desc.v1", "OrderEvent", "order_id"), 0o600); err != nil {
		t.Fatal(err)
	}

	inlineRaw := makeTestDescriptorSetBytes(t, "desc.v2", "ChatFrame", "body")
	dupRaw := makeTestDescriptorSetBytes(t, "dup", "Item", "desc_field")

	reg := NewProtoRegistry()
	st := reg.Load(ProtoSchemaConfig{
		Sources: []string{diskPath},
		Inline: []InlineProto{{
			Name:    "local.proto",
			Content: "syntax = \"proto3\";\npackage dup;\nmessage Item { string local_field = 1; }\n",
		}},
		Descriptors: []InlineDescriptor{
			{Name: "chat.desc", DataB64: base64.StdEncoding.EncodeToString(inlineRaw)},
			{Name: "dup.protoset", DataB64: base64.StdEncoding.EncodeToString(dupRaw)},
		},
	})
	if len(st.Errors) > 0 {
		t.Fatalf("unexpected compile errors: %v", st.Errors)
	}

	if md, ok := reg.MessageDescriptor("desc.v1.OrderEvent"); !ok || md == nil || md.Fields().ByName("order_id") == nil {
		t.Fatalf("expected disk .binpb message desc.v1.OrderEvent to load")
	}
	if md, ok := reg.MessageDescriptor("desc.v2.ChatFrame"); !ok || md == nil || md.Fields().ByName("body") == nil {
		t.Fatalf("expected inline .desc message desc.v2.ChatFrame to load")
	}
	mdLocal, _ := reg.MessageDescriptor("dup.Item")
	if mdLocal == nil || mdLocal.Fields().ByName("local_field") == nil {
		t.Fatalf("local .proto must take priority over descriptor set")
	}

	// Single FileDescriptorProto fallback
	singleFDP := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("single.proto"),
		Package: proto.String("single.v1"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("Ping"),
			Field: []*descriptorpb.FieldDescriptorProto{{
				Name: proto.String("seq"), Number: proto.Int32(1),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:  descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
			}},
		}},
	}
	singleRaw, err := proto.Marshal(singleFDP)
	if err != nil {
		t.Fatal(err)
	}
	st2 := reg.Load(ProtoSchemaConfig{
		Descriptors: []InlineDescriptor{{Name: "single.pb", DataB64: base64.StdEncoding.EncodeToString(singleRaw)}},
	})
	if len(st2.Errors) > 0 {
		t.Fatalf("single FileDescriptorProto fallback errors: %v", st2.Errors)
	}
	if _, ok := reg.MessageDescriptor("single.v1.Ping"); !ok {
		t.Fatalf("expected single.v1.Ping from single FileDescriptorProto fallback")
	}
}

func TestProtoMatchRuleForWebSocket(t *testing.T) {
	reg := NewProtoRegistry()
	st := reg.Load(ProtoSchemaConfig{
		Inline: []InlineProto{{Name: "echo.proto", Content: testSampleProto}},
		Rules: []ProtoMatchRule{
			{
				ID:          "r1",
				Enabled:     true,
				HostPattern: "*.ws.example.com",
				PathPattern: "/stream/*",
				ReqMessage:  "test.v1.EchoRequest",
				RespMessage: "test.v1.EchoResponse",
			},
			{
				ID:          "r2",
				Enabled:     false,
				HostPattern: "disabled.example.com",
				PathPattern: "/*",
				ReqMessage:  "test.v1.EchoRequest",
			},
		},
	})
	if len(st.Errors) > 0 {
		t.Fatalf("unexpected errors: %v", st.Errors)
	}
	reqMsg, respMsg, mReq, mResp := reg.MatchRule("chat.ws.example.com:443", "/stream/v1")
	if !mReq || !mResp || reqMsg != "test.v1.EchoRequest" || respMsg != "test.v1.EchoResponse" {
		t.Fatalf("unexpected MatchRule result: req=%q(%v) resp=%q(%v)", reqMsg, mReq, respMsg, mResp)
	}
	_, _, mReq2, mResp2 := reg.MatchRule("disabled.example.com", "/any")
	if mReq2 || mResp2 {
		t.Fatalf("disabled rule should not match")
	}
	// Service path auto-match
	sReq, sResp, smReq, smResp := reg.MatchRule("other.host", "/test.v1.EchoService/Unary")
	if !smReq || !smResp || sReq != "test.v1.EchoRequest" || sResp != "test.v1.EchoResponse" {
		t.Fatalf("expected service path auto-match, got req=%q(%v) resp=%q(%v)", sReq, smReq, sResp, smResp)
	}
	// Query string & missing leading slash normalization
	sReq2, _, smReq2, _ := reg.MatchRule("other.host", "test.v1.EchoService/Unary?foo=bar")
	if !smReq2 || sReq2 != "test.v1.EchoRequest" {
		t.Fatalf("expected normalized path match, got %q(%v)", sReq2, smReq2)
	}
}

func TestGRPCWireSafeguardsAndCodecFixes(t *testing.T) {
	// 1. uint64 > 2^53-1 encoded as string to prevent JS precision loss
	var raw []byte
	const bigID = uint64(9007199254740993) // 2^53 + 1
	raw = protowire.AppendTag(raw, 1, protowire.VarintType)
	raw = protowire.AppendVarint(raw, bigID)
	raw = protowire.AppendTag(raw, 2, protowire.Fixed64Type)
	raw = protowire.AppendFixed64(raw, bigID)
	// Short printable ASCII "hi" must remain string, not mis-decoded as nested message
	raw = protowire.AppendTag(raw, 3, protowire.BytesType)
	raw = protowire.AppendString(raw, "hi")
	// Large invalid UTF-8 bytes must cap $hex preview
	raw = protowire.AppendTag(raw, 4, protowire.BytesType)
	raw = protowire.AppendBytes(raw, bytes.Repeat([]byte{0xff}, MaxWireHexPreviewBytes+100))

	wire, err := DecodeProtobufWire(raw, 0)
	if err != nil {
		t.Fatalf("DecodeProtobufWire failed: %v", err)
	}
	if s, ok := wire["1"].(string); !ok || s != "9007199254740993" {
		t.Fatalf("expected varint > 2^53-1 as string, got %#v", wire["1"])
	}
	if s, ok := wire["2"].(string); !ok || s != "9007199254740993" {
		t.Fatalf("expected fixed64 > 2^53-1 as string, got %#v", wire["2"])
	}
	if s, ok := wire["3"].(string); !ok || s != "hi" {
		t.Fatalf("expected short printable ASCII to stay string, got %#v", wire["3"])
	}
	if bm, ok := wire["4"].(map[string]any); !ok || bm["$truncated"] != true || len(bm["$hex"].(string)) != MaxWireHexPreviewBytes*2 {
		t.Fatalf("expected truncated hex preview, got %#v", wire["4"])
	}

	// 2. Wire node budget cap
	many := make([]byte, 0, (MaxWireNodes+50)*2)
	for i := 0; i < MaxWireNodes+50; i++ {
		many = append(many, 0x08, 0x01)
	}
	wm, err := DecodeProtobufWire(many, 0)
	if err != nil {
		t.Fatalf("DecodeProtobufWire many failed: %v", err)
	}
	if _, capped := wm["$truncated"]; !capped {
		t.Fatalf("expected $truncated when wire fields exceed %d", MaxWireNodes)
	}

	// 3. Multi-frame cumulative decompression cap (bomb guard)
	var gzBuf bytes.Buffer
	zw := gzip.NewWriter(&gzBuf)
	_, _ = zw.Write(bytes.Repeat([]byte("a"), 1024*1024*3)) // 3MB per frame
	_ = zw.Close()
	gzBytes := gzBuf.Bytes()
	var bombStream bytes.Buffer
	for i := 0; i < 12; i++ { // 36MB > 32MB total cap
		bombStream.Write(buildGRPCFrame(1, gzBytes))
	}
	dec, err := DecodeGRPCFrames(bombStream.Bytes(), "application/grpc+proto", "gzip")
	if err != nil {
		t.Fatalf("DecodeGRPCFrames bomb returned err: %v", err)
	}
	if dec.Warning == "" {
		t.Fatalf("expected cumulative decompression warning")
	}

	// 4. isValidUTF8 must reject mixed binary containing valid ASCII bytes
	if isValidUTF8([]byte{0x61, 0xff, 0x62}) {
		t.Fatalf("isValidUTF8 returned true for invalid UTF-8 bytes")
	}

	// 5. isNoBufferRespContentType excludes gRPC without breaking isStreamingContentType
	if !isNoBufferRespContentType("application/grpc+proto") {
		t.Fatalf("expected gRPC excluded from unknownLen buffering")
	}
	if !isBinaryProtoContentType("application/grpc") || !isBinaryProtoContentType("application/x-protobuf") {
		t.Fatalf("expected binary proto content types detected")
	}

	// 6. Breakpoint edits update/clear Base64 fields
	req := &http.Request{Header: http.Header{"Content-Type": []string{"application/json"}}}
	f := &Flow{ReqBodyRawB64: "b2xk", ReqBodyBase64: "b2xk"}
	body := []byte("old")
	s := New("127.0.0.1:0", nil)
	s.applyRequestEdits("bp-1", f, req, &body, &BreakpointAction{ReqBody: strPtr(`{"new":1}`)})
	if f.ReqBodyRawB64 != "" || f.ReqBodyBase64 != "" {
		t.Fatalf("expected stale raw/base64 cleared after text edit, got raw=%q b64=%q", f.ReqBodyRawB64, f.ReqBodyBase64)
	}

	// 7. ResolveMessage + DecodePayload skips wire when schema matches & reports schema error on failure
	reg := NewProtoRegistry()
	reg.Load(ProtoSchemaConfig{
		Inline: []InlineProto{{Name: "e.proto", Content: `syntax="proto3"; package e; message M { string s = 1; }`}},
	})
	framed, err := reg.EncodePayload("e.M", `{"s":"ok"}`, "grpc", "")
	if err != nil {
		t.Fatal(err)
	}
	dOK, err := reg.DecodePayload(framed, "application/grpc+proto", "", "", "", "resp", "e.M")
	if err != nil || len(dOK.Frames) != 1 || dOK.Frames[0].Wire != nil || dOK.Frames[0].JSON == nil {
		t.Fatalf("expected schema hit to skip wire, got err=%v frames=%+v", err, dOK.Frames)
	}
	badFramed := buildGRPCFrame(0, []byte{0xff, 0xff})
	dBad, err := reg.DecodePayload(badFramed, "application/grpc+proto", "", "", "", "resp", "e.M")
	if err != nil || len(dBad.Frames) != 1 || dBad.Frames[0].Error == "" {
		t.Fatalf("expected schema decode error surfaced, got err=%v frames=%+v", err, dBad.Frames)
	}
}
