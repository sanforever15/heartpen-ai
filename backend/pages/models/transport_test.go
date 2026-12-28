package models_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/models"
)

func TestModelCapabilities(t *testing.T) {
	a, err := desktop.Open(t.TempDir())
	testutil.Must(t, err)
	defer desktop.Close(a)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			if r.Method != "GET" || r.ContentLength > 0 {
				t.Error("查询列表带入请求内容")
			}
			io.WriteString(w, `{"data":[{"id":"m"},{"id":"m"},{"id":"n"}]}`)
		case "/chat/completions":
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"json_schema"`) {
				t.Error("未向模型请求结构化输出")
			}
			answer := `{\"ok\":true}`
			if strings.Contains(string(body), `"model":"n"`) {
				answer = `{\"ok\":true,\"extra\":1}`
			}
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\""+answer+"\"}}]}\n\ndata: [DONE]\n\n")
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer server.Close()
	p, err := a.SaveProvider(models.Provider{Channel: "local", URL: server.URL, Model: "m", Currency: "CNY", Enabled: true}, "")
	testutil.Must(t, err)
	names, err := a.ListProviderModels(p.ID)
	testutil.Must(t, err)
	if strings.Join(names, ",") != "m,n" {
		t.Fatal(names)
	}
	testutil.Must(t, a.TestStructuredOutput(p.ID))
	p, err = models.LookupProvider(a.Models, p.ID)
	testutil.Must(t, err)
	if !p.Structured || p.Tested {
		t.Fatal("结构化与文本独立验证")
	}
	p.Model = "n"
	p, err = a.SaveProvider(p, "")
	testutil.Must(t, err)
	if p.Structured || a.TestStructuredOutput(p.ID) == nil {
		t.Fatal("模型变化或错误格式仍通过")
	}
	testutil.Must(t, a.DisableProvider(p.ID, true))
	if _, err = a.ListProviderModels(p.ID); err == nil {
		t.Fatal("停用后仍可查询")
	}
}

func TestModelBoundary(t *testing.T) {
	for _, bad := range []string{"http://example.org", "https://key@example.org", "https://host?key=1", "http://127.0.0.1.example.org", "https://example.org"} {
		p := models.Provider{Channel: "local", URL: bad, Model: "m", Currency: "USD"}
		if p.Valid() == nil {
			t.Errorf("local accepted %q", bad)
		}
	}
	if store.ByteAt("潮🌊落", 2) != -1 || store.ByteAt("潮🌊落", 3) != 7 || store.ByteAt("潮🌊落", 4) != 10 {
		t.Fatal("UTF16 边界错误")
	}
}

func TestModelStream(t *testing.T) {
	for _, tc := range []struct{ channel, path, data string }{
		{"local", "/chat/completions", "data: {\"choices\":[{\"delta\":{\"content\":\"海\"}}]}\n\ndata: {\"usage\":{\"prompt_tokens\":6,\"completion_tokens\":1}}\n\ndata: [DONE]\n\n"},
		{"claude", "/messages", "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":6}}}\n\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"海\"}}\n\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":1}}\n\ndata: {\"type\":\"message_stop\"}\n\n"},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if r.URL.Path != tc.path || !strings.Contains(string(body), "固定文本") {
				t.Error("请求不符")
			}
			io.WriteString(w, tc.data)
		}))
		var out string
		in, n, err := models.StreamModel(context.Background(), models.Provider{URL: s.URL, Model: "m", Channel: tc.channel}, "", "固定文本", 10, nil, func(chunk string) error { out += chunk; return nil })
		s.Close()
		if err != nil || out != "海" || in != 6 || n != 1 {
			t.Fatalf("%v %s %d %d", err, out, in, n)
		}
	}
}

func TestModelStopReasons(t *testing.T) {
	for _, tc := range []struct {
		channel, data string
		want          error
	}{
		{"claude", "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":6}}}\n\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"海\"}}\n\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"max_tokens\"},\"usage\":{\"output_tokens\":1}}\n\ndata: {\"type\":\"message_stop\"}\n\n", models.ErrTruncated},
		{"openai", "data: {\"choices\":[{\"delta\":{\"content\":\"海\"},\"finish_reason\":\"length\"}]}\n\ndata: {\"usage\":{\"prompt_tokens\":6,\"completion_tokens\":1}}\n\ndata: [DONE]\n\n", models.ErrTruncated},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, tc.data) }))
		in, out, err := models.StreamModel(context.Background(), models.Provider{URL: s.URL, Channel: tc.channel, Model: "m"}, "", "示例", 1, nil, func(string) error { return nil })
		s.Close()
		if err != tc.want || in != 6 || out != 1 {
			t.Fatal(tc.channel, in, out, err)
		}
	}
}

func TestModelNoRedirectOrPartialSuccess(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/r/chat/completions":
			http.Redirect(w, r, "/capture", 307)
		case "/capture":
			t.Error("请求被转发给其他接收方")
		default:
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"未完\"}}]}\n\n")
		}
	}))
	defer s.Close()
	for _, url := range []string{s.URL + "/r", s.URL} {
		_, _, err := models.StreamModel(context.Background(), models.Provider{URL: url, Model: "m", Channel: "local"}, "", "示例", 10, nil, func(string) error { return nil })
		if err == nil {
			t.Fatal("未拒绝跳转或截断")
		}
	}
}
