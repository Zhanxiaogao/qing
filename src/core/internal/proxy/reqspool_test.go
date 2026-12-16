package proxy

// 请求体落盘的回归断言。
//
// 与响应侧 bodyspool_test 的分工：那边钉「响应落盘」，这边钉「请求落盘」。
// 核心不变式只有一条：**落盘文件与客户端收到的请求体逐字节一致** ——
// 尤其是「懒启动跨界 chunk 的尾段切割」（reqSpool.Write 的 tail 计算），
// 少切一段就丢字节、多切一段就重复字节，两者都必须被逐字节断言抓住。

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// readReqSpooledBody 通过公开入口取回请求体落盘正文。
func readReqSpooledBody(t *testing.T, s *Server, id string) []byte {
	t.Helper()
	path, ok := s.ReqBodyFilePath(id)
	if !ok {
		t.Fatalf("会话 %s 没有请求体落盘文件", id)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读请求体落盘文件失败: %v", err)
	}
	return b
}

// TestReqBodySpoolKeepsCompleteBytes 验证：超过捕获上限的请求体完整落盘，
// 文件与上游收到的字节**逐字节一致**，且 Flow 上的元数据齐全。
// 表驱动覆盖「跨界 chunk」的各种相位（含 32KB 读块整除对齐）。
func TestReqBodySpoolKeepsCompleteBytes(t *testing.T) {
	const limit = int64(2048)
	cases := []struct {
		name string
		size int
	}{
		{"超上限1字节", 2049},
		{"超上限一个chunk", 4096},
		{"跨32KB读块", 32*1024 + 100},
		{"32KB读块整除对齐", 32 * 1024},
		{"多块+余数", 3*32*1024 + 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := bytes.Repeat([]byte("ab"), tc.size/2)
			if tc.size%2 == 1 {
				body = append(body, 'c')
			}

			var gotBody []byte
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotBody, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusNoContent)
			}))
			defer upstream.Close()

			s := newTestServer(limit)
			s.SetBodySpool(t.TempDir(), true, 0, 0)
			stubUpstream(s, upstream)
			ch := s.Subscribe()
			defer s.Unsubscribe(ch)

			req := httptest.NewRequest(http.MethodPost, "http://example.com/upload", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/octet-stream")
			s.handlePlainHTTP(httptest.NewRecorder(), req)

			if !bytes.Equal(gotBody, body) {
				t.Fatalf("上游收到 %d 字节，want %d（转发不许被落盘影响）", len(gotBody), len(body))
			}
			f := waitFlow(t, ch)
			if !f.ReqTruncated {
				t.Fatal("请求体超过捕获上限，应标记 ReqTruncated")
			}
			if f.ReqBodyFile == "" {
				t.Fatal("超过捕获上限的请求体应当落盘，但 Flow 上没有文件名")
			}
			if f.ReqBodyFileSize != int64(len(body)) {
				t.Fatalf("落盘大小 = %d，应为 %d", f.ReqBodyFileSize, len(body))
			}
			if f.ReqBodyFileCapped {
				t.Fatal("测试体远小于单文件上限，不应标记 capped")
			}
			if f.ReqBodyKept != limit {
				t.Fatalf("内存副本 = %d，应为上限 %d", f.ReqBodyKept, limit)
			}
			if f.ReqBodySize != len(body) {
				t.Fatalf("请求体真实大小 = %d，应为 %d", f.ReqBodySize, len(body))
			}
			got := readReqSpooledBody(t, s, f.ID)
			if !bytes.Equal(got, body) {
				t.Fatalf("落盘内容与请求体不一致：%d vs %d 字节（懒启动尾段切割有误）", len(got), len(body))
			}
		})
	}
}

// TestReqBodySpoolChunkedLazySmallNoFile 验证懒启动：长度未知且没读满内存副本容量的
// 请求体不建文件 —— 内存副本本身就是完整的，不该给小请求加磁盘 IO。
func TestReqBodySpoolChunkedLazySmallNoFile(t *testing.T) {
	const limit = int64(2048)
	body := []byte(strings.Repeat("x", 1500))

	var gotBody []byte
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()

	s := newTestServer(limit)
	s.SetBodySpool(t.TempDir(), true, 0, 0)
	stubUpstream(s, upstream)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	req := httptest.NewRequest(http.MethodPost, "http://example.com/upload", bytes.NewReader(body))
	req.ContentLength = -1 // 模拟 chunked：长度未知
	req.Header.Set("Content-Type", "text/plain")
	s.handlePlainHTTP(httptest.NewRecorder(), req)

	if !bytes.Equal(gotBody, body) {
		t.Fatalf("上游收到 %d 字节，want %d", len(gotBody), len(body))
	}
	f := waitFlow(t, ch)
	if f.ReqTruncated {
		t.Fatal("1500 < 2048，内存副本完整，不应标截断")
	}
	if f.ReqBodyFile != "" {
		t.Fatalf("小请求不该落盘，却得到文件 %q", f.ReqBodyFile)
	}
	if f.ReqBodyKept != int64(len(body)) {
		t.Fatalf("内存副本 = %d，应为 %d", f.ReqBodyKept, len(body))
	}
}

// TestReqBodySpoolChunkedLazySpillsToFile 验证懒启动的另一侧：长度未知但读满内存副本
// 容量的请求体，从跨界那一刻起落盘，且文件完整（前缀补写 + 尾段切割）。
func TestReqBodySpoolChunkedLazySpillsToFile(t *testing.T) {
	const limit = int64(2048)
	body := bytes.Repeat([]byte("y"), 10000)

	var gotBody []byte
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()

	s := newTestServer(limit)
	s.SetBodySpool(t.TempDir(), true, 0, 0)
	stubUpstream(s, upstream)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	req := httptest.NewRequest(http.MethodPost, "http://example.com/upload", bytes.NewReader(body))
	req.ContentLength = -1 // 模拟 chunked：长度未知 ⇒ 走懒启动
	req.Header.Set("Content-Type", "text/plain")
	s.handlePlainHTTP(httptest.NewRecorder(), req)

	if !bytes.Equal(gotBody, body) {
		t.Fatalf("上游收到 %d 字节，want %d", len(gotBody), len(body))
	}
	f := waitFlow(t, ch)
	if !f.ReqTruncated {
		t.Fatal("10000 > 2048，应标记 ReqTruncated")
	}
	if f.ReqBodyFile == "" {
		t.Fatal("读满内存副本容量后应落盘")
	}
	got := readReqSpooledBody(t, s, f.ID)
	if !bytes.Equal(got, body) {
		t.Fatalf("懒启动落盘内容不一致：%d vs %d 字节", len(got), len(body))
	}
}

// TestReqBodySpoolRemovedWithFlow 验证「会话没了，请求体文件也没了」——
// DeleteByIDs / Clear 两条路径都要清干净（Remove 同时删 resp/req 两个键）。
func TestReqBodySpoolRemovedWithFlow(t *testing.T) {
	const limit = int64(1024)
	body := bytes.Repeat([]byte("z"), 5000)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()

	s := newTestServer(limit)
	dir := t.TempDir()
	s.SetBodySpool(dir, true, 0, 0)
	stubUpstream(s, upstream)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	run := func() *Flow {
		req := httptest.NewRequest(http.MethodPost, "http://example.com/up", bytes.NewReader(body))
		req.Header.Set("Content-Type", "text/plain")
		s.handlePlainHTTP(httptest.NewRecorder(), req)
		return waitFlow(t, ch)
	}

	f1 := run()
	p1, ok := s.ReqBodyFilePath(f1.ID)
	if !ok {
		t.Fatal("第一条会话应有请求体落盘文件")
	}
	if _, err := os.Stat(p1); err != nil {
		t.Fatalf("文件应存在: %v", err)
	}
	if n := s.DeleteByIDs([]string{f1.ID}); n != 1 {
		t.Fatalf("删除会话数 = %d，应为 1", n)
	}
	if _, err := os.Stat(p1); !os.IsNotExist(err) {
		t.Fatalf("删除会话后请求体文件应被删掉: %v", err)
	}

	f2 := run()
	p2, ok := s.ReqBodyFilePath(f2.ID)
	if !ok {
		t.Fatal("第二条会话应有请求体落盘文件")
	}
	s.Clear()
	if _, err := os.Stat(p2); !os.IsNotExist(err) {
		t.Fatalf("清空会话后请求体文件应被删掉: %v", err)
	}
}
