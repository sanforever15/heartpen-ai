package models_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/models"
)

func TestCodexPolicy(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	one := 1.0
	p := models.Provider{Channel: "codex", URL: "https://api.openai.com/v1", Model: "gpt-5.4", Enabled: true, Currency: "USD", Input: &one, Output: &one}
	testutil.Must(t, a.SetBudget("USD", 100, true))
	if e = models.Reserve(a.Models, store.NewID(), "", "测试", p, 1, 32); e == nil {
		t.Error("硬预算应阻止 Codex 调用")
	}
	exe := filepath.Join(t.TempDir(), "codex.exe")
	testutil.Must(t, os.WriteFile(exe, []byte("非官方"), 0600))
	if e = models.VerifyCodex(exe); e == nil {
		t.Fatal("未拒绝假程序")
	}
	if _, e = a.SaveProvider(p, ""); e == nil {
		t.Fatal("未选择程序")
	}
	if e = a.SavePreferences(store.Preferences{Offline: true, FontSize: 17, LineHeight: 2}); e != nil {
		t.Fatal(e)
	}
	if _, e = models.AIKey(a.Models, p); e == nil {
		t.Error("纯离线不得启动 Codex")
	}
}

func TestCodexJSON(t *testing.T) {
	ok := `{"type":"thread.started","thread_id":"x"}
{"type":"turn.started"}
{"type":"item.completed","item":{"type":"agent_message","text":"桃花"}}
{"type":"turn.completed","usage":{"input_tokens":12,"output_tokens":2}}
`
	var text string
	in, out, e := models.CodexReply(strings.NewReader(ok), func(s string) error { text += s; return nil })
	if in != 12 || out != 2 || text != "桃花" || e != nil {
		t.Fatal(in, out, text, e)
	}
	for _, bad := range []string{strings.Replace(ok, "agent_message", "command_execution", 1), strings.Replace(ok, "turn.completed", "turn.failed", 1), ok + "破损", `{"type":"error","message":"私密信息"}`} {
		_, _, e = models.CodexReply(strings.NewReader(bad), func(string) error { return nil })
		if e == nil || strings.Contains(e.Error(), "私密信息") {
			t.Error("未拒绝危险或异常响应")
		}
	}
}

func TestCodexOneRequest(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if strings.Contains(string(data), "额外") || !strings.Contains(string(data), "原文") || !strings.Contains(string(data), `"tool_choice":"none"`) {
			t.Error("转发了预览外内容")
		}
		io.WriteString(w, "data: {\"type\":\"response.output_item.done\",\"item\":{\"type\":\"function_call\"}}\n\n")
	}))
	defer upstream.Close()
	handler := models.CodexGateway(context.Background(), models.Provider{URL: upstream.URL, Model: "test"}, "模拟", "原文", "one", 32, func() bool { return true })
	for i, want := range []int{403, 200, 403} {
		r := httptest.NewRequest("POST", "/responses", strings.NewReader("额外指令"))
		if i > 0 {
			r.Header.Set("Authorization", "Bearer one")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want || w.Body.Len() != 0 {
			t.Fatal("未拦截重复调用或工具响应", i, w.Code)
		}
	}
}

func TestCodexRevokedBeforeDispatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("撤权后发出了请求") }))
	defer server.Close()
	valid := true
	guard := func() bool { return valid }
	h := models.CodexGateway(context.Background(), models.Provider{URL: server.URL}, "模拟", "已撤权内容", "one", 32, guard)
	valid = false
	r := httptest.NewRequest("POST", "/responses", nil)
	r.Header.Set("Authorization", "Bearer one")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("未阻止晚到的 CLI 请求")
	}
}

func TestCodexLocalCLI(t *testing.T) {
	exe := os.Getenv("HEARTPEN_TEST_CODEX")
	if exe == "" {
		t.Skip("可指定已核验的 codex.exe，使用本地模拟接口验证")
	}
	testutil.Must(t, models.VerifyCodex(exe))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var v struct{ Tools []struct{ Type, Name string } }
		if json.Unmarshal(body, &v) != nil || !strings.Contains(string(body), "固定测试") || r.URL.Path != "/responses" {
			t.Errorf("请求异常 %q 长度 %d", r.URL.Path, len(body))
		}
		if len(v.Tools) != 0 || !strings.Contains(string(body), `"max_output_tokens":32`) || !strings.Contains(string(body), `"tool_choice":"none"`) || !strings.Contains(string(body), `"input":"固定测试"`) || r.Header.Get("Authorization") != "Bearer fake-local-only" {
			t.Errorf("工具仍可见 %+v", v.Tools)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"type":"response.created","response":{"id":"r1"}}

data: {"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"m1","role":"assistant","content":[{"type":"output_text","text":"桃花"}]}}

data: {"type":"response.completed","response":{"id":"r1","usage":{"input_tokens":17,"output_tokens":2,"total_tokens":19}}}

`)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	var got string
	in, out, e := models.RunCodex(ctx, models.Provider{CLI: exe, Model: "gpt-5.4", URL: server.URL}, "fake-local-only", "固定测试", 32, func() bool { return true }, func(s string) error { got += s; return nil })
	if e != nil || got != "桃花" || in != 17 || out != 2 {
		t.Fatal(e, got, in, out)
	}
}
