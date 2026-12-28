package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func memoryFinal(t *testing.T, a *App, p, id, text string, facts ...StoryEntry) Chapter {
	t.Helper()
	b := Block{newID(), text}
	ch, err := a.SaveDraft(p, id, 0, []Block{b}, newID())
	must(t, err)
	for i := range facts {
		facts[i].Block = b.ID
	}
	ch, err = a.FinalizeChapter(p, StoryFinal{Chapter: id, Version: ch.Version, Facts: facts, Operation: newID()})
	must(t, err)
	return ch
}

func TestSummaryObserverBackup(t *testing.T) {
	a, p, c := storyFixture(t, 2)
	person, err := a.SaveCharacter(p, StoryEntry{Name: "渡客", From: c[0]})
	must(t, err)
	later, err := a.SaveCharacter(p, StoryEntry{Name: "舟子", From: c[1]})
	must(t, err)
	place, err := a.SaveWorldEntry(p, StoryEntry{Kind: "地点", Name: "码头", From: c[0]})
	must(t, err)
	f := memoryFinal(t, a, p, c[0], "雾中有人登船")
	s := StorySummary{Chapter: c[0], Revision: f.RevisionID, Text: "雾中登船", Observer: person.ID}
	must(t, a.SaveSummary(p, s))
	for _, id := range []string{newID(), place.ID, later.ID} {
		s.Observer = id
		if a.SaveSummary(p, s) == nil {
			t.Error("接受了无效人物视角", s.Observer)
		}
	}
	_, err = a.archive(p)
	must(t, err)
	b, _, err := a.extendedArchive(p)
	must(t, err)
	book, err := a.restore(b)
	must(t, err)
	got, err := a.GetSummary(book.ID, c[0], person.ID)
	must(t, err)
	if got.Text != s.Text {
		t.Fatal("恢复后人物摘要丢失")
	}
}

func TestDisclosureChange(t *testing.T) {
	a, p, c := storyFixture(t, 4)
	hero, e := a.SaveCharacter(p, StoryEntry{Name: "萧陌", From: c[0], Read: c[0]})
	must(t, e)
	ch := memoryFinal(t, a, p, c[2], "渡客过江。")
	must(t, a.SaveSummary(p, StorySummary{Chapter: c[2], Revision: ch.RevisionID, Observer: "读者", Text: "渡客真名是萧陌。"}))
	hero.From, hero.Read = c[1], c[3]
	_, e = a.SaveCharacter(p, hero)
	must(t, e)
	got, e := a.prompt(AIRequest{ProjectID: p, ChapterID: c[2], Version: ch.Version, Observer: "读者", Task: "构思", Text: "下一场怎么写", Limit: 1024}, Provider{})
	must(t, e)
	if strings.Contains(got, "萧陌") {
		t.Fatal(got)
	}
	s, e := a.GetSummary(p, c[2], "读者")
	must(t, e)
	if !s.Stale || s.Text != "" {
		t.Fatal(s)
	}
}

func TestMemoryDependents(t *testing.T) {
	a, p, ids := storyFixture(t, 4)
	memoryFinal(t, a, p, ids[0], "序章。")
	source := memoryFinal(t, a, p, ids[1], "他仍在雾港。")
	next := memoryFinal(t, a, p, ids[2], "异乡来客。")
	locked := memoryFinal(t, a, p, ids[3], "密信。")
	must(t, a.SaveSummary(p, StorySummary{Chapter: ids[3], Observer: "作者", Revision: locked.RevisionID, Text: "留在雾港", Locked: true}))
	must(t, a.SaveSummary(p, StorySummary{Chapter: ids[2], Observer: "读者", Revision: next.RevisionID, Text: "船离港"}))
	got, err := a.storyContext(p, ids[3], "作者")
	must(t, err)
	if !strings.Contains(got, "锁定摘要：留在雾港") {
		t.Error(got)
	}
	_, err = a.SaveDraft(p, ids[1], source.Version, []Block{{newID(), "他走了。"}}, newID())
	must(t, err)
	for i, id := range ids {
		s, err := a.GetSummary(p, id, "作者")
		must(t, err)
		if s.Stale != (i >= 1) {
			t.Errorf("第%d章过期状态错误 %+v", i+1, s)
		}
		if len(s.Pending) != 3 || s.Pending[1].Chapter != ids[2] || s.Pending[1].State != "待重建" || s.Pending[2].State != "待核对" {
			t.Fatal(s.Pending)
		}
	}
	reader, err := a.GetSummary(p, ids[2], "读者")
	must(t, err)
	if len(reader.Pending) > 0 || reader.Text != "" {
		t.Error("受限视角泄漏", reader)
	}
	for _, who := range []string{"作者", "读者"} {
		got, err = a.storyContext(p, ids[3], who)
		must(t, err)
		if strings.Contains(got, "来客") || strings.Contains(got, "船离港") || strings.Contains(got, "雾港") {
			t.Errorf("过期摘要仍可用 %s", got)
		}
	}
	must(t, a.RebuildSummary(p, ids[2]))
	s, err := a.GetSummary(p, ids[2], "作者")
	must(t, err)
	if s.Stale || s.Text != "异乡来客。" {
		t.Fatal(s)
	}
	if err = a.RebuildSummary(p, ids[1]); err == nil {
		t.Error("从过期修订重建")
	}
	_, err = a.MoveSection(p, ids[3], -1)
	must(t, err)
	s, err = a.GetSummary(p, ids[2], "作者")
	must(t, err)
	if !s.Stale {
		t.Error("重排未使后续摘要过期")
	}
	must(t, a.RebuildSummary(p, ids[3]))
	s, err = a.GetSummary(p, ids[3], "作者")
	must(t, err)
	if !s.Locked || !s.Stale || s.Text != "留在雾港" {
		t.Error("锁定稿丢失", s)
	}
}

func TestMemoryRestore(t *testing.T) {
	a, p, ids := storyFixture(t, 2)
	ch := memoryFinal(t, a, p, ids[0], "还未公开的故事。", StoryEntry{Name: "名字"})
	memoryFinal(t, a, p, ids[1], "继续写。")
	data, err := a.archive(p)
	must(t, err)
	copy, err := a.restore(data)
	must(t, err)
	_, err = a.SaveDraft(copy.ID, ids[0], ch.Version, []Block{{newID(), "修改后的正文。"}}, newID())
	must(t, err)
	s, err := a.GetSummary(copy.ID, ids[1], "作者")
	must(t, err)
	if !s.Stale {
		t.Error("备份未重建依赖关系")
	}
	facts, err := a.FindFacts(p, ids[1], "作者", "名字")
	must(t, err)
	if len(facts) != 1 {
		t.Fatal(facts)
	}
	facts[0].Read = ids[1]
	_, err = a.SaveFact(p, facts[0])
	must(t, err)
	s, err = a.GetSummary(p, ids[1], "作者")
	must(t, err)
	if !s.Stale {
		t.Error("披露点改变未使相关摘要过期")
	}
}

func TestMemorySearch(t *testing.T) {
	a, p, ids := storyFixture(t, 4)
	hero, err := a.SaveCharacter(p, StoryEntry{Name: "沈砚", From: ids[0]})
	must(t, err)
	ch := memoryFinal(t, a, p, ids[0], "他在故乡与故人重逢。秘密。", StoryEntry{Name: "在故乡与故人重逢", Read: ids[2], Known: map[string]string{hero.ID: ids[3]}}, StoryEntry{Name: "无关事实"})
	memoryFinal(t, a, p, ids[3], "重逢时揭秘。", StoryEntry{Name: "重逢时揭秘"})
	for _, tc := range []struct {
		who     string
		pos     int
		visible bool
	}{
		{"作者", 0, false}, {"作者", 1, true}, {"读者", 1, false}, {"读者", 2, true}, {hero.ID, 2, false}, {hero.ID, 3, true},
	} {
		got, _, err := a.longMemory(p, ids[tc.pos], tc.who, "再会")
		must(t, err)
		if strings.Contains(got, "故人") != tc.visible || strings.Contains(got, "揭秘") || strings.Contains(got, "秘密") || strings.Contains(got, "无关") {
			t.Errorf("第%d章 %s %s", tc.pos+1, tc.who, got)
		}
	}
	got, err := a.storyContext(p, ids[2], "作者")
	must(t, err)
	if strings.Contains(got, "无关事实") {
		t.Error("绕过检索直接注入全部事实", got)
	}
	got, scope, err := a.longMemory(p, ids[2], "作者", "")
	must(t, err)
	if got != "" || scope == "" {
		t.Error("空查询没有区分历史范围")
	}
	_, err = a.SaveDraft(p, ids[0], ch.Version, []Block{{newID(), "没有见面。"}}, newID())
	must(t, err)
	got, after, err := a.longMemory(p, ids[2], "作者", "再会")
	must(t, err)
	if got != "" || scope == after {
		t.Error("旧稿仍可检索或旧会话仍有效", got)
	}
}

func TestMemoryUpgrade(t *testing.T) {
	a, p, ids := storyFixture(t, 2)
	ch := memoryFinal(t, a, p, ids[0], "故乡")
	memoryFinal(t, a, p, ids[1], "渡口")
	db, err := a.project(p)
	must(t, err)
	_, err = db.Exec("DROP TABLE IF EXISTS story_dependencies; DROP TRIGGER IF EXISTS story_changed; PRAGMA user_version=1")
	must(t, err)
	must(t, db.Close())
	delete(a.books, p)
	_, err = a.SaveDraft(p, ids[0], ch.Version, []Block{{newID(), "山路"}}, newID())
	must(t, err)
	s, err := a.GetSummary(p, ids[1], "作者")
	must(t, err)
	if !s.Stale {
		t.Error("旧库未恢复依赖")
	}
	snapshot, err := readOnlyDB(filepath.Join(a.root, p+".db.记忆升级前"))
	must(t, err)
	defer snapshot.Close()
	before, err := chapterRow(snapshot, ids[0])
	must(t, err)
	if before.Blocks[0].Text != "故乡" {
		t.Error("升级快照丢失正文")
	}
}

func TestParallelDays(t *testing.T) {
	a, p, ids := storyFixture(t, 3)
	memoryFinal(t, a, p, ids[0], "【北境】第十二天，渡河。", StoryEntry{Name: "【北境】第十二天"})
	memoryFinal(t, a, p, ids[1], "【南城】第六天，开市。", StoryEntry{Name: "【南城】第六天"})
	_, err := a.SaveDraft(p, ids[2], 0, []Block{{"a", "【南城】第七天。"}, {"b", "【北境】第十天。"}, {"c", "【南城】第六天。"}}, newID())
	must(t, err)
	issues, err := a.ReviewMemory(p, ids[2], "作者")
	must(t, err)
	if len(issues) != 2 || issues[0].Block != "b" || issues[1].Block != "c" || len(issues[1].Evidence) != 1 || issues[1].Evidence[0].Block != "a" {
		t.Fatal(issues)
	}
}

func TestMemoryTimeline(t *testing.T) {
	a, p, ids := storyFixture(t, 3)
	first := memoryFinal(t, a, p, ids[0], "第十二天，沈砚来到雾港。", StoryEntry{Name: "第十二天，沈砚来到雾港"})
	current, err := a.SaveDraft(p, ids[1], 0, []Block{{newID(), "第九天，他继续向前。"}}, newID())
	must(t, err)
	memoryFinal(t, a, p, ids[2], "第三十天，归来。", StoryEntry{Name: "第三十天，归来"})
	issues, err := a.ReviewMemory(p, ids[1], "作者")
	must(t, err)
	if len(issues) != 1 || issues[0].Block != current.Blocks[0].ID || !strings.Contains(issues[0].Reason, "时间") {
		t.Fatal(issues)
	}
	if len(issues[0].Evidence) != 1 || issues[0].Evidence[0].Text != first.Blocks[0].Text {
		t.Error("缺少原文依据", issues)
	}
	hidden, err := a.ReviewMemory(p, ids[1], "读者")
	must(t, err)
	if len(hidden) != 0 {
		t.Error(hidden)
	}
	ev, err := a.GetEvidence(p, ids[1], "作者", issues[0].Entry)
	must(t, err)
	if ev.Revision != first.RevisionID || ev.Block != first.Blocks[0].ID {
		t.Error(ev)
	}
}

func TestMemoryClue(t *testing.T) {
	a, p, ids := storyFixture(t, 3)
	clue, err := a.SaveClue(p, StoryEntry{Name: "蜡封", From: ids[0], Due: ids[1]})
	must(t, err)
	if clue.Phase != "埋设" {
		t.Error("新伏笔没有默认进度", clue)
	}
	if _, err = a.MoveSection(p, ids[1], -1); err == nil {
		t.Fatal("允许计划早于埋设")
	}
	if _, err = a.SaveClue(p, StoryEntry{Name: "断剑", From: ids[1], Due: ids[0]}); err == nil {
		t.Fatal("允许倒置的计划")
	}
	clue.Phase = "未知"
	if _, err = a.SaveClue(p, clue); err == nil {
		t.Error("无效进度被保存")
	}
	for _, tc := range []struct {
		chapter, observer string
		count             int
	}{
		{ids[1], "作者", 0}, {ids[2], "读者", 0}, {ids[2], "作者", 1},
	} {
		issues, err := a.ReviewMemory(p, tc.chapter, tc.observer)
		must(t, err)
		if len(issues) != tc.count || tc.count == 1 && (issues[0].Entry != clue.ID || !strings.Contains(issues[0].Reason, "逾期")) {
			t.Errorf("伏笔提示 %s %s %v", tc.chapter, tc.observer, issues)
		}
	}
	clue.Phase, clue.From = "推进", ids[1]
	_, err = a.SaveClue(p, clue)
	must(t, err)
	clue.Phase, clue.From = "回收", ids[2]
	_, err = a.SaveClue(p, clue)
	must(t, err)
	if _, err = a.MoveSection(p, ids[2], -1); err == nil {
		t.Fatal("回收章移到了推进章之前")
	}
	issues, err := a.ReviewMemory(p, ids[2], "作者")
	must(t, err)
	if len(issues) != 0 {
		t.Error("回收后仍在提醒", issues)
	}
}
