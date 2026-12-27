package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelBoundary(t *testing.T) {
	for _, bad := range []string{"http://example.org", "https://key@example.org", "https://host?key=1", "http://127.0.0.1.example.org", "https://example.org"} {
		p := Provider{Channel: "local", URL: bad, Model: "m", Currency: "USD"}
		if p.valid() == nil {
			t.Errorf("local accepted %q", bad)
		}
	}
	if byteAt("潮🌊落", 2) != -1 || byteAt("潮🌊落", 3) != 7 || byteAt("潮🌊落", 4) != 10 {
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
		in, n, err := streamModel(context.Background(), Provider{URL: s.URL, Model: "m", Channel: tc.channel}, "", "固定文本", 10, nil, func(chunk string) error { out += chunk; return nil })
		s.Close()
		if err != nil || out != "海" || in != 6 || n != 1 {
			t.Fatalf("%v %s %d %d", err, out, in, n)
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
		_, _, err := streamModel(context.Background(), Provider{URL: url, Model: "m", Channel: "local"}, "", "示例", 10, nil, func(string) error { return nil })
		if err == nil {
			t.Fatal("未拒绝跳转或截断")
		}
	}
}
