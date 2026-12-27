package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// 只使用临时库和合成的两句小说。运行一次最多发起一轮生成。
func TestWritingProvider(t *testing.T) {
	channel := os.Getenv("HEARTPEN_TEST_PROVIDER")
	if channel == "" {
		t.Skip("未指定真实模型验收通道")
	}
	urls := map[string]string{"local": "http://127.0.0.1:18521/v1", "openai": "https://api.openai.com/v1", "claude": "https://api.anthropic.com/v1", "codex": "https://api.openai.com/v1"}
	p := Provider{Channel: channel, URL: urls[channel], Name: "验收", Model: os.Getenv("HEARTPEN_TEST_MODEL"), Enabled: true, Currency: "USD"}
	key := ""
	if channel == "local" {
		if p.Model == "" {
			p.Model = "heartpen-qwen"
		}
		zero := 0.0
		p.Input, p.Output = &zero, &zero
	} else {
		key = os.Getenv("HEARTPEN_TEST_API_KEY")
		if p.URL == "" || p.Model == "" || key == "" || os.Getenv("HEARTPEN_TEST_PAID") != "1" {
			t.Fatal("云端验收须明确指定通道、模型、专用密钥并开启单次付费测试")
		}
		if channel == "codex" {
			p.CLI = os.Getenv("HEARTPEN_TEST_CODEX")
		}
	}
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	p, e = a.SaveProvider(p, key)
	must(t, e)
	if p.HasKey {
		defer deleteModelSecret(p)
	}
	must(t, a.SavePreferences(Preferences{Offline: channel == "local", FontSize: 17, LineHeight: 2}))
	book, e := a.CreateProject(Project{Title: "回声", Mode: "短篇"})
	must(t, e)
	start := Block{newID(), "夜色降临，守塔人听见门外响起三声轻叩。"}
	c, e := a.SaveDraft(book.ID, book.LastID, 0, []Block{start}, newID())
	must(t, e)
	preview, e := a.PreviewContext(AIRequest{ProjectID: book.ID, ChapterID: c.ID, Version: c.Version, Task: "续写", Text: "用中文续写一句悬疑小说，不超过三十字。", Observer: "作者", ProviderID: p.ID, Limit: 96})
	must(t, e)
	if !strings.Contains(preview.Prompt, start.Text) {
		t.Fatal("预览缺少章末")
	}
	id, e := a.StartRun(preview.ID, preview.Token, newID())
	must(t, e)
	deadline := time.Now().Add(90 * time.Second)
	for {
		run, e := a.GetRun(book.ID, id)
		must(t, e)
		if run.Status == "completed" {
			if strings.TrimSpace(run.Text) == "" {
				t.Fatal("无正文")
			}
			t.Logf("收到 %d 字符，事件序号 %d", len([]rune(run.Text)), run.Seq)
			break
		}
		if run.Status != "running" || time.Now().After(deadline) {
			t.Fatalf("生成未完成 %s %s", run.Status, run.Error)
		}
		time.Sleep(120 * time.Millisecond)
	}
	current, e := a.ReadChapter(book.ID, c.ID)
	must(t, e)
	if current.Version != c.Version {
		t.Fatal("候选稿自动写入")
	}
	changed, e := a.ApplyChange(book.ID, id, c.Version, []int{0}, newID())
	must(t, e)
	if len(changed.Blocks) != 2 || changed.Blocks[0] != start || strings.TrimSpace(changed.Blocks[1].Text) == "" {
		t.Fatal("续写未追加")
	}
	restored, e := a.UndoChange(book.ID, id, newID())
	must(t, e)
	if len(restored.Blocks) != 1 || restored.Blocks[0] != start {
		t.Fatal("撤销没有还原原稿")
	}
	account, e := a.QueryUsage()
	must(t, e)
	if len(account.Rows) != 1 {
		t.Fatal("用量记录不唯一")
	}
	row := account.Rows[0]
	t.Logf("回执 %s，输入 %d，输出 %d", row.Status, row.Input, row.Output)
	if channel == "local" && (row.Status != "已回执" || row.Input == 0 || row.Output == 0 || row.Cost == nil || *row.Cost != 0) {
		t.Fatal("本地通道没有正确记录真实用量或零费用")
	}
}
