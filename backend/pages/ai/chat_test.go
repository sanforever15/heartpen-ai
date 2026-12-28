package ai_test

import (
	"encoding/json"
	"strings"
	"testing"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
)

func TestDialogueScope(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	b, e := a.CreateProject(creation.Project{Title: "雾灯", Mode: "长篇"})
	testutil.Must(t, e)
	p, e := a.SaveProvider(models.Provider{Channel: "local", URL: "http://127.0.0.1:18521/v1", Model: "heartpen-qwen", Enabled: true, Currency: "CNY"}, "")
	testutil.Must(t, e)
	q := models.AIRequest{ProjectID: b.ID, ChapterID: b.LastID, Task: "构思", Text: "谁来了", Thread: store.NewID(), ProviderID: p.ID, Observer: "作者", Limit: 200, History: true}
	v, e := a.PreviewContext(q)
	testutil.Must(t, e)
	db, e := a.Store.Project(b.ID)
	testutil.Must(t, e)
	r := ai.AIRun{ID: store.NewID(), Request: q, Destination: v.Destination, Scope: v.Scope, Text: "灯塔守卫", Status: "completed"}
	for i := 0; i < 5; i++ {
		if i > 0 {
			r.Text = "禁止出站"
		}
		switch i {
		case 1:
			r.Request.Observer = "读者"
		case 2:
			r.Request = q
			r.Request.Refs = []string{"撤权"}
		case 3:
			r.Request = q
			r.Request.Version++
		case 4:
			r.Request = q
			r.Destination = "别家"
		}
		raw, _ := json.Marshal(r)
		_, e = db.Exec("INSERT INTO ai_runs(id,thread,chapter,data) VALUES(?,?,?,?)", store.NewID(), q.Thread, b.LastID, string(raw))
		testutil.Must(t, e)
	}
	q.Text = "他为什么来"
	v, e = a.PreviewContext(q)
	testutil.Must(t, e)
	if v.Turns != 1 || !strings.Contains(v.Prompt, "灯塔守卫") || strings.Contains(v.Prompt, "禁止出站") {
		t.Fatal(v.Prompt)
	}
	q.History = false
	v, e = a.PreviewContext(q)
	testutil.Must(t, e)
	if strings.Contains(v.Prompt, "灯塔守卫") {
		t.Fatal("关闭后仍夹带会话")
	}
	c, e := a.SaveDraft(b.ID, b.LastID, 0, []store.Block{{ID: "p", Text: strings.Repeat("潮", 5000) + "落日"}}, store.NewID())
	testutil.Must(t, e)
	q.Version = c.Version
	q.Task = "续写"
	v, e = a.PreviewContext(q)
	testutil.Must(t, e)
	if !v.Clipped || v.Input+q.Limit > 8192 || !strings.Contains(v.Prompt, "落日") {
		t.Fatal("章末未按上下文预算裁剪")
	}
}

func TestPriorManuscript(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 4)
	first := testutil.MemoryFinal(t, a, p, ids[0], strings.Repeat("夜", 600)+"朱砂印藏在匣底")
	end := strings.Repeat("夜", 499) + "🌧"
	previous, err := a.SaveDraft(p, ids[1], 0, []store.Block{{ID: "p", Text: "舍弃前缀" + end}, {ID: "space", Text: "　\t\u00a0"}, {ID: "blank", Text: ""}}, store.NewID())
	testutil.Must(t, err)
	previous, err = a.FinalizeChapter(p, memory.StoryFinal{Chapter: ids[1], Version: previous.Version, Operation: store.NewID()})
	testutil.Must(t, err)
	testutil.MemoryFinal(t, a, p, ids[3], "朱砂印未来秘密")
	provider, err := a.SaveProvider(models.Provider{Channel: "local", URL: "http://127.0.0.1:18521/v1", Model: "heartpen-qwen", Enabled: true, Currency: "CNY"}, "")
	testutil.Must(t, err)
	q := models.AIRequest{ProjectID: p, ChapterID: ids[2], Task: "构思", Text: "谁来了", ProviderID: provider.ID, Observer: "作者", Limit: 100}
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	_, err = db.Exec("DELETE FROM summaries")
	testutil.Must(t, err)
	continuation := q
	continuation.Task = "续写"
	next, err := a.PreviewContext(continuation)
	testutil.Must(t, err)
	if !strings.Contains(next.Prompt, end) || strings.Contains(next.Prompt, "舍弃前缀") {
		t.Fatal("未取上一章最后非空段的末尾 500 字", next.Prompt)
	}
	_, err = a.SaveDraft(p, ids[1], previous.Version, []store.Block{{ID: "p", Text: "未定稿"}}, store.NewID())
	testutil.Must(t, err)
	next, err = a.PreviewContext(continuation)
	testutil.Must(t, err)
	if strings.Contains(next.Prompt, "上一章结尾") {
		t.Fatal("携带了失效定稿或越章取材")
	}
	v, err := a.PreviewContext(q)
	testutil.Must(t, err)
	if strings.Contains(v.Prompt, "匣底") {
		t.Fatal("未经选择携带原文")
	}
	testutil.Must(t, json.Unmarshal([]byte(`{"recall":"朱砂印"}`), &q))
	v, err = a.PreviewContext(q)
	testutil.Must(t, err)
	if !strings.Contains(v.Prompt, "藏在匣底") || strings.Contains(v.Prompt, "未来秘密") {
		t.Fatal(v.Prompt)
	}
	q.Observer = "读者"
	if _, err = a.PreviewContext(q); err == nil {
		t.Fatal("受限视角泄露原稿")
	}
	_, err = a.SaveDraft(p, ids[0], first.Version, []store.Block{{ID: store.NewID(), Text: "已撤回"}}, store.NewID())
	testutil.Must(t, err)
	if _, err = a.StartRun(v.ID, v.Token, store.NewID()); err == nil || !strings.Contains(err.Error(), "PREVIEW_EXPIRED") {
		t.Fatal(err)
	}
}

func TestRebaseEdit(t *testing.T) {
	c := creation.Chapter{Version: 2, Blocks: []store.Block{{ID: "p", Text: "新增🌊海风轻吹"}}}
	r := ai.AIRun{Status: "completed", Text: "晚风", Request: models.AIRequest{Version: 1, Task: "润色", Selection: &models.AISelection{First: "p", Last: "p", Text: "海风", From: 0, To: 2}}}
	got, e := ai.CandidateBlocks(r, c, []int{0})
	testutil.Must(t, e)
	if got[0].Text != "新增🌊晚风轻吹" {
		t.Fatal(got)
	}
	for _, s := range []string{"新增海风海风", "海风渐强，海风轻吹", "新文字"} {
		c.Blocks[0].Text = s
		if _, e = ai.CandidateBlocks(r, c, []int{0}); e == nil {
			t.Fatal("不唯一或已修改的选区必须拒绝")
		}
	}
}
