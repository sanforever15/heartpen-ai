package memory_test

import (
	"encoding/json"
	"strings"
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
)

func TestSummaryConflict(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	testutil.MemoryFinal(t, a, p, c[0], "渡船开了。")
	old, err := a.GetSummary(p, c[0], "作者")
	testutil.Must(t, err)
	locked := old
	locked.Text, locked.Locked = "手工锁定的摘要", true
	testutil.Must(t, a.SaveSummary(p, locked))
	testutil.MemoryFinal(t, a, p, c[1], "渡船靠岸。")
	old.Text = "未刷新的旧稿"
	if err = a.SaveSummary(p, old); err == nil {
		t.Fatal("旧稿覆盖了已锁定的摘要")
	}
	if err = a.RebuildSummary(p, c[0], old.Snapshot); err == nil {
		t.Fatal("旧窗口误报已重建")
	}
	now, err := a.GetSummary(p, c[0], "作者")
	testutil.Must(t, err)
	later, err := a.GetSummary(p, c[1], "作者")
	testutil.Must(t, err)
	if now.Text != locked.Text || !now.Locked || later.Stale {
		t.Fatal(now, later)
	}
	now.Text = "修改后的摘要"
	if err = a.SaveSummary(p, now); err == nil {
		t.Fatal("锁定稿未确认就被覆盖")
	}
	now.ConfirmLocked = true
	testutil.Must(t, a.SaveSummary(p, now))
	if err = a.SaveSummary(p, now); err == nil {
		t.Fatal("过期的覆盖确认仍有效")
	}
	reader := memory.StorySummary{Chapter: c[0], Revision: now.Current, Observer: "读者", Text: "读者前情", Locked: true}
	testutil.Must(t, a.SaveSummary(p, reader))
	now.Observer = "读者"
	if err = a.SaveSummary(p, now); err == nil {
		t.Fatal("作者确认可用于读者视角")
	}
	reader, err = a.GetSummary(p, c[0], "读者")
	testutil.Must(t, err)
	if reader.Text != "读者前情" || !reader.Locked {
		t.Fatal(reader)
	}
	reader.ConfirmLocked, reader.Locked = true, false
	testutil.Must(t, a.SaveSummary(p, reader))
	if err = a.SaveSummary(p, reader); err == nil {
		t.Fatal("锁状态变化后未检测到过期版本")
	}
}

func TestSummaryChangeInvalidatesLaterContext(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 3)
	testutil.MemoryFinal(t, a, p, c[0], "出发。")
	next := testutil.MemoryFinal(t, a, p, c[1], "途中。")
	testutil.SaveAuthorSummary(t, a, p, c[0], "前往云城", false)
	testutil.SaveAuthorSummary(t, a, p, c[1], "即将到达云城", true)
	testutil.Must(t, a.SaveSummary(p, memory.StorySummary{Chapter: c[1], Revision: next.RevisionID, Observer: "读者", Text: "仍在途中"}))
	testutil.SaveAuthorSummary(t, a, p, c[0], "前往云城", false)
	got, err := a.GetSummary(p, c[1], "作者")
	testutil.Must(t, err)
	if got.Stale {
		t.Fatal("重复保存相同文本不应影响后章")
	}
	testutil.SaveAuthorSummary(t, a, p, c[0], "前往雪城", false)
	got, err = a.GetSummary(p, c[1], "作者")
	testutil.Must(t, err)
	if !got.Stale || !got.Locked || got.Text != "即将到达云城" || len(got.Pending) != 1 || got.Pending[0].State != "待核对" {
		t.Error(got)
	}
	reader, err := a.GetSummary(p, c[1], "读者")
	testutil.Must(t, err)
	if reader.Stale {
		t.Error("作者摘要修改影响了读者视角")
	}
	msg, err := ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: c[2], Task: "构思", Text: "下一章", Limit: 256, Observer: "作者"}, models.Provider{})
	testutil.Must(t, err)
	if strings.Contains(msg, "云城") || !strings.Contains(msg, "雪城") {
		t.Error(msg)
	}
	testutil.SaveAuthorSummary(t, a, p, c[1], "即将到达云城", true)
	current, err := a.GetSummary(p, c[0], "作者")
	testutil.Must(t, err)
	testutil.Must(t, a.RebuildSummary(p, c[0], current.Snapshot))
	got, err = a.GetSummary(p, c[1], "作者")
	testutil.Must(t, err)
	if !got.Stale {
		t.Error("离线重建改变了前情，后章仍有效")
	}
}

func TestDraftEvidenceSummary(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 3)
	first, e := a.SaveDraft(p, c[0], 0, []store.Block{{ID: "p", Text: "守城人是青鸾。"}}, store.NewID())
	testutil.Must(t, e)
	hero, e := a.SaveCharacter(p, store.StoryEntry{Name: "青鸾", From: c[0], Read: c[0], Block: "p"})
	testutil.Must(t, e)
	next := testutil.MemoryFinal(t, a, p, c[1], "来客过桥。")
	testutil.Must(t, a.SaveSummary(p, memory.StorySummary{Chapter: c[1], Revision: next.RevisionID, Observer: "读者", Text: "青鸾守城"}))
	testutil.SaveAuthorSummary(t, a, p, c[1], "青鸾守城", true)
	_, e = a.SaveDraft(p, c[0], first.Version, []store.Block{{ID: "p", Text: "城内无人。"}}, store.NewID())
	testutil.Must(t, e)
	_, e = a.GetCharacter(p, c[2], "读者", hero.ID)
	if e == nil {
		t.Fatal("人物证据未过期")
	}
	locked, e := a.GetSummary(p, c[1], "作者")
	testutil.Must(t, e)
	if !locked.Stale || !locked.Locked || locked.Text != "青鸾守城" {
		t.Error("锁定摘要应保留并待核对", locked)
	}
	s, e := a.GetSummary(p, c[1], "读者")
	testutil.Must(t, e)
	got, e := ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: c[2], Observer: "读者", Task: "构思", Text: "继续", Limit: 1024}, models.Provider{})
	testutil.Must(t, e)
	if !s.Stale || s.Text != "" || strings.Contains(got, "青鸾") {
		t.Errorf("后章摘要过期=%v，读者请求 %s", s.Stale, got)
	}
}

func TestStoryOfflineSummary(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	blocks := []store.Block{{ID: store.NewID(), Text: "开头。" + strings.Repeat("很久以前。", 150)}, {ID: store.NewID(), Text: "中途发现了线索。"}, {ID: store.NewID(), Text: "凶手逃走了。"}}
	ch, err := a.SaveDraft(p, c[0], 0, blocks, store.NewID())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.FinalizeChapter(p, memory.StoryFinal{Chapter: c[0], Version: ch.Version, Operation: store.NewID()}); err != nil {
		t.Fatal(err)
	}
	s, err := a.GetSummary(p, c[0], "作者")
	if err != nil || !strings.Contains(s.Text, "开头") || !strings.Contains(s.Text, "线索") || !strings.Contains(s.Text, "逃走") {
		t.Fatal(s, err)
	}
	current, err := ai.PriorStoryContext(a.AI, p, c[0], "作者")
	if err != nil || current != "" {
		t.Fatal("生成摘要时重复了本章摘要", current, err)
	}
	next, err := ai.PriorStoryContext(a.AI, p, c[1], "作者")
	if err != nil || !strings.Contains(next, "逃走") {
		t.Fatal(next, err)
	}
}

func TestStoryModelCandidate(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	ch, err := a.SaveDraft(p, c[0], 0, []store.Block{{ID: store.NewID(), Text: "他回到了故乡。"}}, store.NewID())
	if err != nil {
		t.Fatal(err)
	}
	ch, err = a.FinalizeChapter(p, memory.StoryFinal{Chapter: c[0], Version: ch.Version, Operation: store.NewID()})
	if err != nil {
		t.Fatal(err)
	}
	db, err := a.Store.Project(p)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := a.SaveProvider(models.Provider{Channel: "local", URL: "http://127.0.0.1:18521/v1", Model: "heartpen-qwen", Enabled: true, Currency: "CNY"}, "")
	testutil.Must(t, err)
	testutil.Must(t, a.SavePlan(p, "总纲", "未来剧情"))
	candidate := func(task, text string) ai.AIRun {
		v, err := a.PreviewContext(models.AIRequest{ProjectID: p, ChapterID: c[0], Version: ch.Version, Observer: "作者", Task: task, Limit: 200, ProviderID: provider.ID})
		testutil.Must(t, err)
		if strings.Contains(v.Prompt, "未来剧情") {
			t.Fatal("记忆任务夹带规划")
		}
		return ai.AIRun{ID: store.NewID(), Status: "completed", Text: text, Request: v.Request, Scope: v.Scope}
	}
	run := candidate("前情摘要", "他重返故乡。")
	insert := func(r ai.AIRun) {
		buffer, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, c[0], string(buffer)); err != nil {
			t.Fatal(err)
		}
	}
	insert(run)
	obsolete := run
	obsolete.ID, obsolete.Scope = store.NewID(), "旧上下文"
	insert(obsolete)
	review := candidate("一致性检查", "动机待核实。第1段「他回到了故乡」；第1段「捏造的话」；第9段「他回到了故乡」。")
	insert(review)
	notes, err := a.StoryCandidates(p, c[0], "作者", "一致性检查")
	if err != nil || len(notes) != 1 || len(notes[0].Evidence) != 1 || notes[0].Evidence[0].Block != ch.Blocks[0].ID || notes[0].Evidence[0].Text != "他回到了故乡" {
		t.Fatal("模型引文未与原文对照", notes, err)
	}
	wrong := run
	wrong.ID = store.NewID()
	wrong.Request.ChapterID = c[1]
	insert(wrong)
	wrong = run
	wrong.ID = store.NewID()
	wrong.Request.Observer = "读者"
	insert(wrong)
	wrong = run
	wrong.ID = store.NewID()
	wrong.Status = "cancelled"
	insert(wrong)
	candidates, err := a.StoryCandidates(p, c[0], "作者", "前情摘要")
	if err != nil || len(candidates) != 1 || candidates[0].ID != run.ID {
		t.Fatal(candidates, err)
	}
	hidden, err := a.StoryCandidates(p, c[0], "读者", "前情摘要")
	if len(hidden) != 0 {
		t.Fatal("读者看到作者候选", hidden, err)
	}
	s, err := a.GetSummary(p, c[0], "作者")
	if err != nil || s.Text == run.Text {
		t.Fatal("自动采纳了候选", err)
	}
	s.RunID = wrong.ID
	s.Text = run.Text
	if err = a.SaveSummary(p, s); err == nil {
		t.Fatal("采纳了取消的请求")
	}
	s.RunID = run.ID
	if err = a.SaveSummary(p, s); err != nil {
		t.Fatal(err)
	}
	old := s
	saved, err := a.GetSummary(p, c[0], "作者")
	testutil.Must(t, err)
	if saved.Text != run.Text {
		t.Fatal("采纳的摘要未保存")
	}
	_, err = a.SaveCharacter(p, store.StoryEntry{Name: "后来者", From: c[0]})
	testutil.Must(t, err)
	if err = a.SaveSummary(p, old); err == nil {
		t.Fatal("设定变化后仍能采纳原候选")
	}
	ch, err = a.SaveDraft(p, c[0], ch.Version, ch.Blocks, store.NewID())
	if err != nil {
		t.Fatal(err)
	}
	if err = a.SaveSummary(p, old); err == nil {
		t.Fatal("旧候选覆盖新版本")
	}
	candidates, err = a.StoryCandidates(p, c[0], "作者", "前情摘要")
	if err != nil || len(candidates) != 0 {
		t.Fatal(candidates, err)
	}
}
