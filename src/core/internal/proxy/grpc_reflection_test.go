package proxy

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"qing/core/internal/testutil"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func buildTestReflectionFrame(raw []byte) []byte {
	var hdr [5]byte
	binary.BigEndian.PutUint32(hdr[1:5], uint32(len(raw)))
	return append(hdr[:], raw...)
}

func encodeListServicesResp(names ...string) []byte {
	var list []byte
	for _, n := range names {
		var item []byte
		item = protowire.AppendTag(item, 1, protowire.BytesType)
		item = protowire.AppendString(item, n)
		list = protowire.AppendTag(list, 1, protowire.BytesType)
		list = protowire.AppendBytes(list, item)
	}
	var resp []byte
	resp = protowire.AppendTag(resp, 6, protowire.BytesType)
	resp = protowire.AppendBytes(resp, list)
	return resp
}

func encodeFileDescResp(fdps ...*descriptorpb.FileDescriptorProto) []byte {
	var fdr []byte
	for _, fdp := range fdps {
		b, _ := proto.Marshal(fdp)
		fdr = protowire.AppendTag(fdr, 1, protowire.BytesType)
		fdr = protowire.AppendBytes(fdr, b)
	}
	var resp []byte
	resp = protowire.AppendTag(resp, 4, protowire.BytesType)
	resp = protowire.AppendBytes(resp, fdr)
	return resp
}

func newFakeReflectionServer(t *testing.T, onlyAlpha bool) *httptest.Server {
	t.Helper()
	dep := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("dep.proto"),
		Package: proto.String("demo"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Shared"), Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("id"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
			}},
		},
	}
	svc := &descriptorpb.FileDescriptorProto{
		Name:       proto.String("svc.proto"),
		Package:    proto.String("demo"),
		Syntax:     proto.String("proto3"),
		Dependency: []string{"dep.proto"},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Req"), Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("shared"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".demo.Shared")},
			}},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{Name: proto.String("PingService"), Method: []*descriptorpb.MethodDescriptorProto{
				{Name: proto.String("Ping"), InputType: proto.String(".demo.Req"), OutputType: proto.String(".demo.Shared")},
			}},
		},
	}

	mux := http.NewServeMux()
	handleRefl := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc")
		w.Header().Set("Trailer", "Grpc-Status, Grpc-Message")
		fl, _ := w.(http.Flusher)
		for {
			var hdr [5]byte
			if _, err := io.ReadFull(r.Body, hdr[:]); err != nil {
				break
			}
			ln := binary.BigEndian.Uint32(hdr[1:5])
			msg := make([]byte, ln)
			if ln > 0 {
				if _, err := io.ReadFull(r.Body, msg); err != nil {
					break
				}
			}
			num, _, n := protowire.ConsumeTag(msg)
			if n < 0 {
				break
			}
			val, _ := protowire.ConsumeString(msg[n:])
			switch num {
			case 7:
				_, _ = w.Write(buildTestReflectionFrame(encodeListServicesResp("demo.PingService", "grpc.reflection.v1.ServerReflection")))
			case 4:
				_, _ = w.Write(buildTestReflectionFrame(encodeFileDescResp(svc)))
			case 3:
				if val == "dep.proto" {
					_, _ = w.Write(buildTestReflectionFrame(encodeFileDescResp(dep)))
				}
			}
			if fl != nil {
				fl.Flush()
			}
		}
		w.Header().Set("Grpc-Status", "0")
	}

	if onlyAlpha {
		mux.HandleFunc(reflectionPathV1, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Grpc-Status", "12")
			w.Header().Set("Grpc-Message", "unimplemented")
			w.WriteHeader(http.StatusOK)
		})
		mux.HandleFunc(reflectionPathV1Alpha, handleRefl)
	} else {
		mux.HandleFunc(reflectionPathV1, handleRefl)
	}

	srv := httptest.NewServer(h2c.NewHandler(mux, &http2.Server{}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestH2CClient() *http.Client {
	d := &net.Dialer{Timeout: testutil.RelaxUpper(5 * time.Second)}
	return &http.Client{
		Transport: &http2.Transport{
			AllowHTTP: true,
			DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
				return d.DialContext(ctx, network, addr)
			},
		},
	}
}

func TestFetchReflectionV1AndFallbackV1Alpha(t *testing.T) {
	timeout := testutil.RelaxUpper(5 * time.Second)
	client := newTestH2CClient()

	s1 := newFakeReflectionServer(t, false)
	entry1, err := FetchReflection(t.Context(), client, ReflectionRequest{
		Target:   s1.Listener.Addr().String(),
		Protocol: "grpc-h2c",
		Timeout:  timeout,
	})
	if err != nil {
		t.Fatalf("v1 reflection failed: %v", err)
	}
	if entry1.Version != "v1" || len(entry1.Services) != 1 || entry1.Services[0] != "demo.PingService" {
		t.Fatalf("unexpected v1 entry: %+v", entry1)
	}
	if len(entry1.FilesB64) != 2 {
		t.Fatalf("expected 2 files (svc + dep), got %d", len(entry1.FilesB64))
	}

	// 验证持久化缓存读写 + 合并进 ProtoRegistry
	cachePath := filepath.Join(t.TempDir(), "proto_reflection_cache.json")
	if err := SaveReflectionCache(cachePath, map[string]ReflectionCacheEntry{entry1.Target: *entry1}); err != nil {
		t.Fatalf("SaveReflectionCache failed: %v", err)
	}
	loaded, err := LoadReflectionCache(cachePath)
	if err != nil {
		t.Fatalf("LoadReflectionCache failed: %v", err)
	}
	reg := NewProtoRegistry()
	st := reg.SetReflectionFiles(ReflectionCacheToDescriptors(loaded))
	if len(st.Errors) > 0 {
		t.Fatalf("SetReflectionFiles errors: %v", st.Errors)
	}
	if _, ok := reg.MethodDescriptor("/demo.PingService/Ping"); !ok {
		t.Fatalf("expected /demo.PingService/Ping from reflection cache")
	}

	// v1 返回 UNIMPLEMENTED(12) 时自动回退 v1alpha
	s2 := newFakeReflectionServer(t, true)
	entry2, err := FetchReflection(t.Context(), client, ReflectionRequest{
		Target:   s2.Listener.Addr().String(),
		Protocol: "grpc-h2c",
		Timeout:  timeout,
	})
	if err != nil {
		t.Fatalf("v1alpha fallback failed: %v", err)
	}
	if entry2.Version != "v1alpha" || len(entry2.FilesB64) != 2 {
		t.Fatalf("unexpected v1alpha entry: %+v", entry2)
	}
}
