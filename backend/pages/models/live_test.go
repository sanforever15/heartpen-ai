package models_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/models"
)

// 只使用临时库和合成小说。云端最多发起一轮，本地额外验证追问及能力检测。
func TestWritingProvider(t *testing.T) {
	channel := os.Getenv("HEARTPEN_TEST_PROVIDER")
	if channel == "" {
		t.Skip("未指定真实模型验收通道")
	}
	urls := map[string]string{"local": "http://127.0.0.1:18521/v1", "openai": "https://api.openai.com/v1", "claude": "https://api.anthropic.com/v1", "codex": "https://api.openai.com/v1"}
	p := models.Provider{Channel: channel, URL: urls[channel], Name: "验收", Model: os.Getenv("HEARTPEN_TEST_MODEL"), Enabled: true, Currency: "USD"}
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
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	p, e = a.SaveProvider(p, key)
	testutil.Must(t, e)
	if p.HasKey {
		defer models.DeleteModelSecret(p)
	}
	testutil.Must(t, a.SavePreferences(store.Preferences{Offline: channel == "local", FontSize: 17, LineHeight: 2}))
	book, e := a.CreateProject(creation.Project{Title: "回声", Mode: "短篇"})
	testutil.Must(t, e)
	start := store.Block{ID: store.NewID(), Text: "夜色降临，守塔人听见门外响起三声轻叩。"}
	c, e := a.SaveDraft(book.ID, book.LastID, 0, []store.Block{start}, store.NewID())
	testutil.Must(t, e)
	preview, e := a.PreviewContext(models.AIRequest{ProjectID: book.ID, ChapterID: c.ID, Version: c.Version, Task: "续写", Text: "用中文续写一句悬疑小说，不超过三十字。", Observer: "作者", ProviderID: p.ID, Limit: 96})
	testutil.Must(t, e)
	if !strings.Contains(preview.Prompt, start.Text) {
		t.Fatal("预览缺少章末")
	}
	var measured int
	if channel == "local" && p.Model == "heartpen-qwen" {
		measured, e = a.CountLocalInput(preview.ID, preview.Token)
		testutil.Must(t, e)
		t.Logf("本地分词 %d，保守预留 %d", measured, preview.Input)
	}
	id, e := a.StartRun(preview.ID, preview.Token, store.NewID())
	testutil.Must(t, e)
	deadline := time.Now().Add(90 * time.Second)
	for {
		run, e := a.GetRun(book.ID, id)
		testutil.Must(t, e)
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
	testutil.Must(t, e)
	if measured > 0 {
		q := preview.Request
		q.Task, q.Text, q.History = "构思", "上文的悬念是什么？请用一句话回答。", true
		follow, e := a.PreviewContext(q)
		testutil.Must(t, e)
		if follow.Turns != 1 || !strings.Contains(follow.Prompt, preview.Request.Text) {
			t.Fatal("真实追问缺少上文")
		}
		fid, e := a.StartRun(follow.ID, follow.Token, store.NewID())
		testutil.Must(t, e)
		for {
			next, e := a.GetRun(book.ID, fid)
			testutil.Must(t, e)
			if next.Status == "completed" && strings.TrimSpace(next.Text) != "" {
				t.Log("同会话追问已完成")
				break
			}
			if next.Status != "running" || time.Now().After(deadline) {
				t.Fatal("追问失败", next.Error)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if current.Version != c.Version {
		t.Fatal("候选稿自动写入")
	}
	changed, e := a.ApplyChange(book.ID, id, c.Version, []int{0}, store.NewID())
	testutil.Must(t, e)
	if len(changed.Blocks) != 2 || changed.Blocks[0] != start || strings.TrimSpace(changed.Blocks[1].Text) == "" {
		t.Fatal("续写未追加")
	}
	restored, e := a.UndoChange(book.ID, id, store.NewID())
	testutil.Must(t, e)
	if len(restored.Blocks) != 1 || restored.Blocks[0] != start {
		t.Fatal("撤销没有还原原稿")
	}
	account, e := a.QueryUsage()
	testutil.Must(t, e)
	want := 1
	if measured > 0 {
		want++
	}
	if len(account.Rows) != want {
		t.Fatal("用量记录不唯一")
	}
	row := account.Rows[want-1]
	if measured > 0 && row.Input != measured {
		t.Errorf("实测分词 %d 与回执 %d 不同", measured, row.Input)
	}
	t.Logf("回执 %s，输入 %d，输出 %d", row.Status, row.Input, row.Output)
	if channel == "local" && (row.Status != "已回执" || row.Input == 0 || row.Output == 0 || row.Cost == nil || *row.Cost != 0) {
		t.Fatal("本地通道没有正确记录真实用量或零费用")
	}
	if measured > 0 {
		testutil.Must(t, a.TestProvider(p.ID))
		p, e = models.LookupProvider(a.Models, p.ID)
		testutil.Must(t, e)
		if !p.Tested || !p.UsageVerified || p.TestTime == "" {
			t.Fatal("未记录本地生成及计量能力")
		}
		t.Logf("本机连接测试 %d 毫秒", p.TestMillis)
		names, err := a.ListProviderModels(p.ID)
		testutil.Must(t, err)
		t.Log("本机模型目录", names)
		testutil.Must(t, a.TestStructuredOutput(p.ID))
		p, e = models.LookupProvider(a.Models, p.ID)
		testutil.Must(t, e)
		if !p.Structured || !p.Tested {
			t.Fatal("未分别保留文本与 JSON 测试结果")
		}
		t.Log("本机 JSON 样例通过")
	}
}
