package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func storyFixture(t *testing.T, n int) (*App, string, []string) {
	t.Helper()
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.close)
	p, err := a.CreateProject(Project{Title: "雾港", Mode: "长篇"})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{p.LastID}
	for i := 2; i <= n; i++ {
		c, err := a.SaveSection(p.ID, Section{Title: fmt.Sprintf("第%d章", i)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	return a, p.ID, ids
}

func TestStoryPerspective(t *testing.T) {
	a, p, c := storyFixture(t, 18)
	hero, err := a.SaveCharacter(p, StoryEntry{Name: "沈砚", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	spy, err := a.SaveCharacter(p, StoryEntry{Name: "陆遥", From: c[0], Read: c[0], Known: map[string]string{hero.ID: c[0]}})
	if err != nil {
		t.Fatal(err)
	}
	secret := StoryEntry{Name: "烬门", Kind: "宗门", From: c[12], Read: c[15], Known: map[string]string{hero.ID: c[17]}}
	group, err := a.SaveWorldEntry(p, secret)
	if err != nil {
		t.Fatal(err)
	}
	secret.Name, secret.Left, secret.Right = "归属", spy.ID, group.ID
	if _, err = a.SaveRelation(p, secret); err != nil {
		t.Fatal(err)
	}
	for _, step := range []int{15, 16, 18} {
		for _, who := range []string{"作者", "读者", hero.ID} {
			g, err := a.QueryGraph(p, c[step-1], who, GraphFilter{})
			if err != nil {
				t.Fatal(err)
			}
			buf, _ := json.Marshal(g)
			txt, err := a.storyContext(p, c[step-1], who)
			if err != nil {
				t.Fatal(err)
			}
			want := who == "作者" || who == "读者" && step >= 16 || step >= 18
			if strings.Contains(string(buf), "烬门") != want || strings.Contains(txt, "烬门") != want || (len(g.Edges) == 1) != want {
				t.Fatalf("第%d章 %s 可见性错误 %s / %s", step, who, buf, txt)
			}
		}
	}
	other, err := a.SaveWorldEntry(p, StoryEntry{Name: "水部", Kind: "宗门", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	secret.Right = other.ID
	if _, err = a.SaveRelation(p, secret); err == nil {
		t.Fatal("互斥归属被允许")
	}
}

func TestStoryDraftEvidence(t *testing.T) {
	a, p, c := storyFixture(t, 2)
	ch, err := a.readChapter(p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	ch.Blocks[0].Text = "沈砚首次登场。"
	ch, err = a.saveChapter(p, c[0], ch.Version, ch.Blocks, newID(), "")
	if err != nil {
		t.Fatal(err)
	}
	hero, err := a.SaveCharacter(p, StoryEntry{Name: "沈砚", From: c[0], Block: ch.Blocks[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := a.GetEvidence(p, c[1], "作者", hero.ID)
	if err != nil || proof.Text != "沈砚首次登场。" || proof.Revision == "" {
		t.Fatal(proof, err)
	}
	second, err := a.SaveCharacter(p, StoryEntry{Name: "砚", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	ev, err := a.SaveEvent(p, StoryEntry{Name: "初遇", From: c[0], People: []string{second.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if err = a.MergeCharacters(p, c[1], second.ID, hero.ID, "砚", "行者"); err != nil {
		t.Fatal(err)
	}
	events, err := a.ListEvents(p, c[1], "作者")
	if err != nil || len(events) != 1 || events[0].ID != ev.ID || events[0].People[0] != hero.ID {
		t.Fatal(events, err)
	}
	if err = a.UndoMerge(p, hero.ID); err != nil {
		t.Fatal(err)
	}
	events, err = a.ListEvents(p, c[1], "作者")
	if err != nil || events[0].People[0] != second.ID {
		t.Fatal(events, err)
	}
}

func TestStoryFactRequiresEvidence(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	if _, err := a.SaveFact(p, StoryEntry{Name: "无依据", From: c[0]}); err == nil {
		t.Fatal("无依据的推测被写为事实")
	}
}

func TestStoryRefinalizeRejectsPreviousFact(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	ch, err := a.readChapter(p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	ch.Blocks[0].Text = "风吹树叶，火光熄灭。"
	ch, err = a.SaveDraft(p, c[0], ch.Version, ch.Blocks, newID())
	if err != nil {
		t.Fatal(err)
	}
	req := StoryFinal{Chapter: c[0], Operation: newID(), Version: ch.Version, Facts: []StoryEntry{{Block: ch.Blocks[0].ID, Name: "错误判断"}}}
	ch, err = a.FinalizeChapter(p, req)
	if err != nil {
		t.Fatal(err)
	}
	req.Operation, req.Version, req.Facts = newID(), ch.Version, nil
	if _, err = a.FinalizeChapter(p, req); err != nil {
		t.Fatal(err)
	}
	got, err := a.storyContext(p, c[0], "作者")
	if err != nil || strings.Contains(got, "错误判断") {
		t.Fatal(got, err)
	}
}

func TestStoryCorrectLearningDate(t *testing.T) {
	a, p, c := storyFixture(t, 3)
	hero, err := a.SaveCharacter(p, StoryEntry{Name: "沈砚", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	skill, err := a.SaveWorldEntry(p, StoryEntry{Name: "听火诀", From: c[0], Kind: "技能"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := a.SaveRelation(p, StoryEntry{Name: "习得", Left: hero.ID, Right: skill.ID, From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	e.From = c[2]
	if _, err = a.SaveRelation(p, e); err != nil {
		t.Fatal(err)
	}
	ch, err := a.readChapter(p, c[1])
	if err != nil {
		t.Fatal(err)
	}
	ch.Blocks[0].Text = "沈砚使出听火诀。"
	if _, err = a.SaveDraft(p, c[1], ch.Version, ch.Blocks, newID()); err != nil {
		t.Fatal(err)
	}
	issues, err := a.ReviewMemory(p, c[1], "作者")
	if err != nil || len(issues) != 1 || issues[0].Block != ch.Blocks[0].ID {
		t.Fatal(issues, err)
	}
	g, err := a.QueryGraph(p, c[1], "作者", GraphFilter{})
	if err != nil || len(g.Edges) > 0 {
		t.Fatal("旧习得日期仍在生效", g, err)
	}
}

func TestStoryFinalizeRollbackAndStale(t *testing.T) {
	a, p, c := storyFixture(t, 2)
	chapter, err := a.readChapter(p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	chapter.Blocks[0].Text = "陆遥暗投烬门"
	chapter, err = a.saveChapter(p, c[0], chapter.Version, chapter.Blocks, newID(), "")
	if err != nil {
		t.Fatal(err)
	}
	req := StoryFinal{Chapter: c[0], Version: chapter.Version, Operation: newID(), Facts: []StoryEntry{{Name: "陆遥暗投", Block: chapter.Blocks[0].ID}, {Name: "缺失证据", Block: "bad"}}}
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
	g, err := a.QueryGraph(p, c[1], "作者", GraphFilter{})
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
	if err = a.SaveSummary(p, StorySummary{Chapter: c[0], Revision: final.RevisionID, Text: "秘密前情", Observer: "作者", Locked: true}); err != nil {
		t.Fatal(err)
	}
	txt, err := a.storyContext(p, c[1], "作者")
	if err != nil || !strings.Contains(txt, "秘密前情") {
		t.Fatal(txt, err)
	}
	txt, err = a.storyContext(p, c[1], "读者")
	if err != nil || txt != "" {
		t.Fatal("未披露摘要泄漏", txt, err)
	}
	chapter.Blocks[0].Text = "雾散了"
	if _, err = a.saveChapter(p, c[0], final.Version, chapter.Blocks, newID(), ""); err != nil {
		t.Fatal(err)
	}
	txt, err = a.storyContext(p, c[1], "作者")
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

func TestStoryRouteReview(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	north, err := a.SaveWorldEntry(p, StoryEntry{Name: "北门", Kind: "地点", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	pier, err := a.SaveWorldEntry(p, StoryEntry{Name: "潮汐台", Kind: "地点", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.SaveRoute(p, StoryEntry{Name: "步行", Left: north.ID, Right: pier.ID, Minutes: 30, From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	ch, err := a.readChapter(p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	ch.Blocks[0].Text = "他步行从北门到潮汐台，一刻钟内往返。"
	if _, err = a.saveChapter(p, c[0], ch.Version, ch.Blocks, newID(), ""); err != nil {
		t.Fatal(err)
	}
	issues, err := a.ReviewMemory(p, c[0], "作者")
	if err != nil || len(issues) != 1 || issues[0].Entry != r.ID || issues[0].Block != ch.Blocks[0].ID {
		t.Fatal(issues, err)
	}
}
