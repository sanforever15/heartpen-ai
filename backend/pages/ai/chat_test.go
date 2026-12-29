package ai_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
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

func TestIncompleteRewrite(t *testing.T) {
	for _, tc := range []struct{ text, reason, status string }{
		{" 　 ", "stop", "failed"},
		{"\u200b\u200d\ufeff", "stop", "failed"},
		{"她说：👩\u200d💻", "stop", "completed"},
		{"光线刚刚", "length", "truncated"},
		{"完整改稿。", "stop", "completed"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			a, p, c := testutil.StoryFixture(t, 1)
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q},\"finish_reason\":%q}]}\n\ndata: [DONE]\n\n", tc.text, tc.reason)
			}))
			defer s.Close()
			pr, err := a.SaveProvider(models.Provider{Channel: "local", Model: "test", Enabled: true, Currency: "CNY", URL: s.URL}, "")
			testutil.Must(t, err)
			ch, err := a.SaveDraft(p, c[0], 0, []store.Block{{ID: "a", Text: "原稿。"}}, store.NewID())
			testutil.Must(t, err)
			v, err := a.PreviewContext(models.AIRequest{ProjectID: p, ChapterID: c[0], ProviderID: pr.ID, Task: "改写", Observer: "作者", Version: ch.Version, Limit: 64, Selection: &models.AISelection{First: "a", Last: "a", To: 3, Text: "原稿。"}})
			testutil.Must(t, err)
			id, err := a.StartRun(v.ID, v.Token, store.NewID())
			testutil.Must(t, err)
			a.Models.Jobs.WG.Wait()
			run, err := a.GetRun(p, id)
			testutil.Must(t, err)
			list, err := a.ListCandidates(p, c[0])
			testutil.Must(t, err)
			_, applyErr := a.ApplyChange(p, id, ch.Version, []int{0}, store.NewID())
			got, err := a.ReadChapter(p, c[0])
			testutil.Must(t, err)
			ok := tc.status == "completed"
			want := "原稿。"
			if ok {
				want = tc.text
			}
			if run.Status != tc.status || (len(list) == 1) != ok || (applyErr == nil) != ok || got.Blocks[0].Text != want || !ok && run.Error == "" {
				t.Fatalf("状态 %s，候选 %d，采纳 %v，正文 %q", run.Status, len(list), applyErr, got.Blocks[0].Text)
			}
		})
	}
}

func dialogueRuns(t *testing.T, history ...bool) (*desktop.App, string, models.AIRequest, []string) {
	a, p, c := testutil.StoryFixture(t, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"红莲。\\n晚风。\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(s.Close)
	pr, err := a.SaveProvider(models.Provider{Channel: "local", URL: s.URL, Model: "test", Enabled: true, Currency: "CNY"}, "")
	testutil.Must(t, err)
	q := models.AIRequest{ProjectID: p, ChapterID: c[0], Task: "续写", ProviderID: pr.ID, Observer: "作者", Limit: 100}
	var ids []string
	for i, useHistory := range history {
		q.History = useHistory
		v, err := a.PreviewContext(q)
		testutil.Must(t, err)
		q.Thread = v.Request.Thread
		want := 0
		if useHistory {
			want = min(6, i)
		}
		if v.Turns != want {
			t.Fatal("引用历史轮数不符", i, v.Turns)
		}
		id, err := a.StartRun(v.ID, v.Token, store.NewID())
		testutil.Must(t, err)
		a.Models.Jobs.WG.Wait()
		ids = append(ids, id)
	}
	return a, p, q, ids
}

func TestIndirectDialogueDependencies(t *testing.T) {
	// 第八轮引用第二轮和五轮独立回复，第一轮已在窗口之外。
	a, p, q, ids := dialogueRuns(t, true, true, false, false, false, false, false, true)
	testutil.Must(t, a.RejectCandidate(p, ids[0], []int{0}))
	v, err := a.PreviewContext(q)
	testutil.Must(t, err)
	if v.Turns != 5 {
		t.Errorf("应只保留独立回复，实际引用 %d 轮", v.Turns)
	}
	scope, err := a.PreviewChangeScope(p, ids[7])
	testutil.Must(t, err)
	if scope == "" {
		t.Fatal("未提示间接引用的首轮已被部分拒绝")
	}
	if _, err = a.ApplyChange(p, ids[7], 0, []int{0}, store.NewID()); err == nil {
		t.Fatal("未确认就采纳间接依赖稿")
	}
	testutil.Must(t, a.RejectCandidate(p, ids[0], []int{1}))
	if _, err = a.ApplyChangeAt(p, ids[7], 0, []int{0}, store.NewID(), scope); err == nil {
		t.Fatal("首轮全部拒绝后仍沿用旧确认")
	}
	scope, err = a.PreviewChangeScope(p, ids[7])
	testutil.Must(t, err)
	_, err = a.ApplyChangeAt(p, ids[7], 0, []int{0}, store.NewID(), scope)
	testutil.Must(t, err)
}

func TestDialogueDependencies(t *testing.T) {
	a, p, _, ids := dialogueRuns(t, true, true, false)
	var err error
	scope := func(id string) string {
		value, err := a.PreviewChangeScope(p, id)
		testutil.Must(t, err)
		return value
	}
	if scope(ids[0]) != "" || scope(ids[1]) != "" {
		t.Fatal("新增无关对话触发了确认")
	}
	testutil.Must(t, a.RejectCandidate(p, ids[0], []int{0}))
	partial := scope(ids[1])
	if partial == "" || scope(ids[2]) != "" {
		t.Fatal("应仅提醒实际引用了被拒回复的候选")
	}
	if _, err = a.ApplyChange(p, ids[1], 0, []int{0}, store.NewID()); err == nil {
		t.Fatal("直接采纳了依赖被拒回复的候选")
	}
	testutil.Must(t, a.RejectCandidate(p, ids[0], []int{1}))
	if _, err = a.ApplyChangeAt(p, ids[1], 0, []int{0}, store.NewID(), partial); err == nil {
		t.Fatal("整轮拒绝后仍接受旧确认")
	}
	got, err := a.ApplyChangeAt(p, ids[1], 0, []int{0}, store.NewID(), scope(ids[1]))
	testutil.Must(t, err)
	if got.Version != 1 || got.Blocks[1].Text != "红莲。" {
		t.Fatal(got)
	}
}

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
	r := ai.AIRun{ID: store.NewID(), Request: q, HistoryIDs: []string{}, Destination: v.Destination, Scope: v.Scope, Text: "灯塔守卫", Status: "completed"}
	for i := 0; i < 6; i++ {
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
		case 5:
			r.Destination = v.Destination
			r.HistoryIDs = nil // 旧版开启了历史，但无法确认引用范围。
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

func TestContinuationEcho(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 2)
	const last = "雾港封渡的第三夜，旧灯忽然响了。在灯芯下找到船票。"
	first := testutil.MemoryFinal(t, a, p, ids[0], last)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", "沈砚在雾港封渡的第三夜，旧灯忽然响了！他举起灯。\r\n\r\n船票上竟写着明天的日期。\n"+last+"\n沈砚在灯芯下找到了船票。")
	}))
	defer server.Close()
	pr, err := a.SaveProvider(models.Provider{Channel: "local", Model: "test", Enabled: true, Currency: "CNY", URL: server.URL}, "")
	testutil.Must(t, err)
	for _, q := range []models.AIRequest{
		{ChapterID: ids[0], Version: first.Version},
		{ChapterID: ids[1]},
		{ChapterID: ids[1], SkipPlan: true},
	} {
		q.ProjectID, q.ProviderID, q.Observer, q.Task, q.Limit = p, pr.ID, "作者", "续写", 100
		v, err := a.PreviewContext(q)
		testutil.Must(t, err)
		if !q.SkipPlan && strings.Count(v.Prompt, last) != 1 {
			t.Fatal("章末与自动摘录重复发送", v.Prompt)
		}
		id, err := a.StartRun(v.ID, v.Token, store.NewID())
		testutil.Must(t, err)
		a.Models.Jobs.WG.Wait()
		r, err := a.GetRun(p, id)
		testutil.Must(t, err)
		if r.Status != "completed" || !q.SkipPlan && !slices.Equal(r.Repeated, []int{0, 3, 4}) || q.SkipPlan && len(r.Repeated) != 0 {
			t.Fatalf("未按实际发送的章末标记段落：%+v", r)
		}
	}
}

func TestVisibleContinuation(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 2)
	for i, id := range ids {
		ch, err := a.SaveDraft(p, id, 0, []store.Block{{ID: "a", Text: "密信在砚台里。"}, {ID: "b", Text: "\u200b\ufeff"}}, store.NewID())
		testutil.Must(t, err)
		q := models.AIRequest{ProjectID: p, ChapterID: id, Version: ch.Version, Task: "续写", Observer: "作者", Limit: 100}
		text, err := ai.Prompt(a.AI, q, models.Provider{})
		testutil.Must(t, err)
		if !strings.Contains(text, `"章末":"密信在砚台里。"`) {
			t.Error("当前章末未跳过不可见段", text)
		}
		if i == 0 {
			_, err = a.FinalizeChapter(p, memory.StoryFinal{Chapter: id, Version: ch.Version, Operation: store.NewID()})
			testutil.Must(t, err)
			q.ChapterID, q.Version = ids[1], 0
			text, err = ai.Prompt(a.AI, q, models.Provider{})
			testutil.Must(t, err)
			if !strings.Contains(text, `"上一章结尾":"密信在砚台里。"`) {
				t.Error("上一章结尾未跳过不可见段", text)
			}
		}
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
