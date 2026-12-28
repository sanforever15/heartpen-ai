package memory_test

import (
	"strings"
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/graph"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
)

func TestStoryFactRequiresEvidence(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	if _, err := a.SaveFact(p, store.StoryEntry{Name: "无依据", From: c[0]}); err == nil {
		t.Fatal("无依据的推测被写为事实")
	}
}

func TestStoryRefinalizeRejectsPreviousFact(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 3)
	ch, err := creation.LoadChapter(a.Creation, p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	ch.Blocks[0].Text = "风吹树叶，火光熄灭。"
	ch, err = a.SaveDraft(p, c[0], ch.Version, ch.Blocks, store.NewID())
	if err != nil {
		t.Fatal(err)
	}
	req := memory.StoryFinal{Chapter: c[0], Operation: store.NewID(), Version: ch.Version, Facts: []store.StoryEntry{{Block: ch.Blocks[0].ID, Name: "错误判断"}}}
	ch, err = a.FinalizeChapter(p, req)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := a.FindFacts(p, c[0], "作者", "错误判断")
	testutil.Must(t, err)
	if len(facts) != 1 {
		t.Fatal(facts)
	}
	later := facts[0]
	later.From, later.Detail = c[1], "后章补充说明"
	_, err = a.SaveFact(p, later)
	testutil.Must(t, err)
	req.Operation, req.Version, req.Facts = store.NewID(), ch.Version, nil
	if _, err = a.FinalizeChapter(p, req); err != nil {
		t.Fatal(err)
	}
	got, err := ai.StoryContext(a.AI, p, c[0], "作者")
	if err != nil || strings.Contains(got, "错误判断") {
		t.Fatal(got, err)
	}
	facts, err = a.FindFacts(p, c[2], "作者", "错误判断")
	testutil.Must(t, err)
	if len(facts) != 0 {
		t.Error("旧事实的后章版本仍能检索")
	}
	// 模拟旧版留下的后章记录，未标记过期但引用的定稿已被替换。
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	_, err = db.Exec("UPDATE story_entries SET stale=0 WHERE id=? AND chapter=?", later.ID, c[1])
	testutil.Must(t, err)
	prompt, err := ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: c[2], Observer: "作者", Task: "构思", Text: "判断", Limit: 128}, models.Provider{})
	testutil.Must(t, err)
	if strings.Contains(prompt, "错误判断") {
		t.Error("旧事实进入构思请求", prompt)
	}
	if _, err = a.SaveFact(p, later); err == nil {
		t.Error("旧窗口重新启用了已撤销事实")
	}
}

func TestStoryFinalizeRollbackAndStale(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	chapter, err := creation.LoadChapter(a.Creation, p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	chapter.Blocks[0].Text = "陆遥暗投烬门"
	chapter, err = creation.SaveChapter(a.Creation, p, c[0], chapter.Version, chapter.Blocks, store.NewID(), "")
	if err != nil {
		t.Fatal(err)
	}
	req := memory.StoryFinal{Chapter: c[0], Version: chapter.Version, Operation: store.NewID(), Facts: []store.StoryEntry{{Name: "陆遥暗投", Block: chapter.Blocks[0].ID}, {Name: "缺失证据", Block: "bad"}}}
	if _, err = a.FinalizeChapter(p, req); err == nil {
		t.Fatal("错误证据未回滚")
	}
	req.Facts = req.Facts[:1]
	final, err := a.FinalizeChapter(p, req)
	if err != nil {
		t.Fatal(err)
	}
	again, err := a.FinalizeChapter(p, req)
	if err != nil || again.Version != final.Version {
		t.Fatal("定稿重试", err)
	}
	g, err := a.QueryGraph(p, c[1], "作者", graph.GraphFilter{})
	if err != nil || len(g.Nodes) != 1 {
		t.Fatal(g, err)
	}
	id := g.Nodes[0].ID
	e, err := a.GetEvidence(p, c[1], "作者", id)
	if err != nil || e.Text != "陆遥暗投烬门" || e.Revision != final.RevisionID {
		t.Fatal(e, err)
	}
	if _, err = a.GetEvidence(p, c[1], "读者", id); err == nil {
		t.Fatal("未披露证据泄漏")
	}
	if err = a.SaveSummary(p, memory.StorySummary{Chapter: c[0], Revision: final.RevisionID, Text: "秘密前情", Observer: "作者", Locked: true}); err != nil {
		t.Fatal(err)
	}
	txt, err := ai.StoryContext(a.AI, p, c[1], "作者")
	if err != nil || !strings.Contains(txt, "秘密前情") {
		t.Fatal(txt, err)
	}
	txt, err = ai.StoryContext(a.AI, p, c[1], "读者")
	if err != nil || txt != "" {
		t.Fatal("未披露摘要泄漏", txt, err)
	}
	chapter.Blocks[0].Text = "雾散了"
	if _, err = creation.SaveChapter(a.Creation, p, c[0], final.Version, chapter.Blocks, store.NewID(), ""); err != nil {
		t.Fatal(err)
	}
	txt, err = ai.StoryContext(a.AI, p, c[1], "作者")
	if err != nil || txt != "" {
		t.Fatal("失效内容进入上下文", txt, err)
	}
	e, err = a.GetEvidence(p, c[1], "作者", id)
	if err != nil || !e.Stale || e.Text != "陆遥暗投烬门" {
		t.Fatal(e, err)
	}
	sum, err := a.GetSummary(p, c[0], "作者")
	if err != nil || !sum.Stale || sum.Text != "秘密前情" || !sum.Locked {
		t.Fatal(sum, err)
	}
}
