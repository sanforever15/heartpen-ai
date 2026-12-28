package memory_test

import (
	"path/filepath"
	"strings"
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
	"heartpen-ai/pages/shared"
)

func TestObserverLifetime(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 5)
	who, err := a.SaveCharacter(p, store.StoryEntry{Name: "过客", From: c[1], To: c[2]})
	testutil.Must(t, err)
	for _, i := range []int{0, 3} {
		if _, err = a.SaveWorldEntry(p, store.StoryEntry{Kind: "规则", From: c[0], Name: "密令", Known: map[string]string{who.ID: c[i]}}); err == nil {
			t.Error("接受了人物有效期外的知情时间", i)
		}
		if _, err = ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: c[i], Task: "构思", Text: "继续", Limit: 256, Observer: who.ID}, models.Provider{}); err == nil {
			t.Error("允许使用失效视角", i)
		}
		if _, err = a.GetSummary(p, c[i], who.ID); err == nil {
			t.Error("允许读取失效视角摘要", i)
		}
	}
	_, err = a.SaveWorldEntry(p, store.StoryEntry{Kind: "规则", From: c[0], Name: "密令", Known: map[string]string{who.ID: c[2]}})
	testutil.Must(t, err)
	if _, err = a.MoveSection(p, c[2], -1); err == nil {
		t.Error("允许把知情章移到人物登场前")
	}
	who.To = c[1]
	if _, err = a.SaveCharacter(p, who); err == nil {
		t.Error("允许人物在得知密令前退场")
	}
	who.From, who.To = c[4], ""
	_, err = a.SaveCharacter(p, who)
	testutil.Must(t, err)
	for _, i := range []int{2, 4} {
		text, e := ai.StoryContext(a.AI, p, c[i], who.ID)
		testutil.Must(t, e)
		if !strings.Contains(text, "密令") {
			t.Fatal("结束章或再次登场时应保留已知信息", i)
		}
	}
}

func TestKnowledgeStatus(t *testing.T) {
	for _, status := range []string{"归档", "草案", "废止"} {
		t.Run(status, func(t *testing.T) {
			a, p, c := testutil.StoryFixture(t, 3)
			who, err := a.SaveCharacter(p, store.StoryEntry{Name: "行者", From: c[0]})
			testutil.Must(t, err)
			who.From, who.Status = c[1], status
			_, err = a.SaveCharacter(p, who)
			testutil.Must(t, err)
			rule := store.StoryEntry{Kind: "规则", Name: "暗号是玄鸟", From: c[0], Known: map[string]string{who.ID: c[1]}}
			if _, err = a.SaveWorldEntry(p, rule); err == nil {
				t.Fatal("允许在无效人物视角下新增知情")
			}
			who.From, who.Status = c[2], "已确认"
			_, err = a.SaveCharacter(p, who)
			testutil.Must(t, err)
			rule.Known[who.ID] = c[0]
			rule, err = a.SaveWorldEntry(p, rule)
			testutil.Must(t, err)
			q := models.AIRequest{ProjectID: p, ChapterID: c[2], Observer: who.ID, Task: "构思", Text: "下一步", Limit: 256}
			text, err := ai.Prompt(a.AI, q, models.Provider{})
			testutil.Must(t, err)
			if !strings.Contains(text, rule.Name) {
				t.Fatal("丢失有效期内的知情记录")
			}
			db, err := a.Store.Project(p)
			testutil.Must(t, err)
			_, err = db.Exec("UPDATE story_entries SET body=json_set(body,'$.known',json_object(?,?)) WHERE id=?", who.ID, c[1], rule.ID)
			testutil.Must(t, err)
			text, err = ai.Prompt(a.AI, q, models.Provider{})
			testutil.Must(t, err)
			issues, err := a.ReviewMemory(p, c[2], "作者")
			testutil.Must(t, err)
			if strings.Contains(text, rule.Name) || len(issues) != 1 || issues[0].Entry != rule.ID {
				t.Fatal("旧知情记录未隔离或未提示核对", text, issues)
			}
		})
	}
}

func TestLegacyKnowledge(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 3)
	who, err := a.SaveCharacter(p, store.StoryEntry{Name: "行者", From: c[0], To: c[0]})
	testutil.Must(t, err)
	who.From, who.To = c[2], ""
	_, err = a.SaveCharacter(p, who)
	testutil.Must(t, err)
	rule, err := a.SaveWorldEntry(p, store.StoryEntry{Kind: "规则", Name: "隐城规则", From: c[0]})
	testutil.Must(t, err)
	// 模拟旧版允许在人物退场期间得知设定。
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	_, err = db.Exec("UPDATE story_entries SET body=json_set(body,'$.known',json_object(?,?)) WHERE id=?", who.ID, c[1], rule.ID)
	testutil.Must(t, err)
	normal, err := shared.BuildArchive(a.Shared, p)
	testutil.Must(t, err)
	extended, _, err := shared.ExtendedArchive(a.Shared, p)
	testutil.Must(t, err)
	for _, data := range [][]byte{normal, extended} {
		book, err := shared.Restore(a.Shared, data)
		testutil.Must(t, err)
		list, err := a.ListWorldEntries(book.ID, c[2], "作者")
		testutil.Must(t, err)
		if len(list) != 1 || list[0].Known[who.ID] != c[1] {
			t.Fatal("恢复丢失原始知情记录", list)
		}
		issues, err := a.ReviewMemory(book.ID, c[2], "作者")
		testutil.Must(t, err)
		if len(issues) != 1 || issues[0].Entry != rule.ID || !strings.Contains(issues[0].Reason, "第 2 章") {
			t.Fatal("未标明待核对设定和得知章节", issues)
		}
		q := models.AIRequest{ProjectID: book.ID, ChapterID: c[2], Observer: who.ID, Task: "构思", Text: "下一步", Limit: 256}
		text, err := ai.Prompt(a.AI, q, models.Provider{})
		testutil.Must(t, err)
		if strings.Contains(text, rule.Name) {
			t.Fatal("退场期间获知的设定进入人物提示词", text)
		}
		list[0].Known[who.ID] = c[0]
		_, err = a.SaveWorldEntry(book.ID, list[0])
		testutil.Must(t, err)
		issues, err = a.ReviewMemory(book.ID, c[2], "作者")
		testutil.Must(t, err)
		text, err = ai.Prompt(a.AI, q, models.Provider{})
		testutil.Must(t, err)
		if len(issues) != 0 || !strings.Contains(text, rule.Name) {
			t.Fatal("更正后未恢复正常知情", issues, text)
		}
	}
	_, err = db.Exec("UPDATE story_entries SET body=json_set(body,'$.known',json_object(?,?)) WHERE id=?", who.ID, "不存在", rule.ID)
	testutil.Must(t, err)
	if _, err = shared.BuildArchive(a.Shared, p); err == nil {
		t.Fatal("允许备份引用不存在的得知章节")
	}
}

func TestSummaryObserverBackup(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	person, err := a.SaveCharacter(p, store.StoryEntry{Name: "渡客", From: c[0]})
	testutil.Must(t, err)
	later, err := a.SaveCharacter(p, store.StoryEntry{Name: "舟子", From: c[1]})
	testutil.Must(t, err)
	place, err := a.SaveWorldEntry(p, store.StoryEntry{Kind: "地点", Name: "码头", From: c[0]})
	testutil.Must(t, err)
	f := testutil.MemoryFinal(t, a, p, c[0], "雾中有人登船")
	s := memory.StorySummary{Chapter: c[0], Revision: f.RevisionID, Text: "雾中登船", Observer: person.ID}
	testutil.Must(t, a.SaveSummary(p, s))
	for _, id := range []string{store.NewID(), place.ID, later.ID} {
		s.Observer = id
		if a.SaveSummary(p, s) == nil {
			t.Error("接受了无效人物视角", s.Observer)
		}
	}
	_, err = shared.BuildArchive(a.Shared, p)
	testutil.Must(t, err)
	b, _, err := shared.ExtendedArchive(a.Shared, p)
	testutil.Must(t, err)
	book, err := shared.Restore(a.Shared, b)
	testutil.Must(t, err)
	got, err := a.GetSummary(book.ID, c[0], person.ID)
	testutil.Must(t, err)
	if got.Text != s.Text {
		t.Fatal("恢复后人物摘要丢失")
	}
}

func TestDisclosureChange(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 4)
	hero, e := a.SaveCharacter(p, store.StoryEntry{Name: "萧陌", From: c[0], Read: c[0]})
	testutil.Must(t, e)
	ch := testutil.MemoryFinal(t, a, p, c[2], "渡客过江。")
	testutil.Must(t, a.SaveSummary(p, memory.StorySummary{Chapter: c[2], Revision: ch.RevisionID, Observer: "读者", Text: "渡客真名是萧陌。"}))
	hero.From, hero.Read = c[1], c[3]
	_, e = a.SaveCharacter(p, hero)
	testutil.Must(t, e)
	got, e := ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: c[2], Version: ch.Version, Observer: "读者", Task: "构思", Text: "下一场怎么写", Limit: 1024}, models.Provider{})
	testutil.Must(t, e)
	if strings.Contains(got, "萧陌") {
		t.Fatal(got)
	}
	s, e := a.GetSummary(p, c[2], "读者")
	testutil.Must(t, e)
	if !s.Stale || s.Text != "" {
		t.Fatal(s)
	}
}

func TestMemoryDependents(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 4)
	testutil.MemoryFinal(t, a, p, ids[0], "序章。")
	source := testutil.MemoryFinal(t, a, p, ids[1], "他仍在雾港。")
	next := testutil.MemoryFinal(t, a, p, ids[2], "异乡来客。")
	testutil.MemoryFinal(t, a, p, ids[3], "密信。")
	testutil.SaveAuthorSummary(t, a, p, ids[3], "留在雾港", true)
	testutil.Must(t, a.SaveSummary(p, memory.StorySummary{Chapter: ids[2], Observer: "读者", Revision: next.RevisionID, Text: "船离港"}))
	got, err := ai.StoryContext(a.AI, p, ids[3], "作者")
	testutil.Must(t, err)
	if !strings.Contains(got, "锁定摘要：留在雾港") {
		t.Error(got)
	}
	_, err = a.SaveDraft(p, ids[1], source.Version, []store.Block{{ID: store.NewID(), Text: "他走了。"}}, store.NewID())
	testutil.Must(t, err)
	for i, id := range ids {
		s, err := a.GetSummary(p, id, "作者")
		testutil.Must(t, err)
		if s.Stale != (i >= 1) {
			t.Errorf("第%d章过期状态错误 %+v", i+1, s)
		}
		if len(s.Pending) != 3 || s.Pending[1].Chapter != ids[2] || s.Pending[1].State != "待重建" || s.Pending[2].State != "待核对" {
			t.Fatal(s.Pending)
		}
	}
	reader, err := a.GetSummary(p, ids[2], "读者")
	testutil.Must(t, err)
	if len(reader.Pending) > 0 || reader.Text != "" {
		t.Error("受限视角泄漏", reader)
	}
	for _, who := range []string{"作者", "读者"} {
		got, err = ai.StoryContext(a.AI, p, ids[3], who)
		testutil.Must(t, err)
		if strings.Contains(got, "来客") || strings.Contains(got, "船离港") || strings.Contains(got, "雾港") {
			t.Errorf("过期摘要仍可用 %s", got)
		}
	}
	s, err := a.GetSummary(p, ids[2], "作者")
	testutil.Must(t, err)
	testutil.Must(t, a.RebuildSummary(p, ids[2], s.Snapshot))
	s, err = a.GetSummary(p, ids[2], "作者")
	testutil.Must(t, err)
	if s.Stale || s.Text != "异乡来客。" {
		t.Fatal(s)
	}
	s, err = a.GetSummary(p, ids[1], "作者")
	testutil.Must(t, err)
	if err = a.RebuildSummary(p, ids[1], s.Snapshot); err == nil {
		t.Error("从过期修订重建")
	}
	_, err = a.MoveSection(p, ids[3], -1)
	testutil.Must(t, err)
	s, err = a.GetSummary(p, ids[2], "作者")
	testutil.Must(t, err)
	if !s.Stale {
		t.Error("重排未使后续摘要过期")
	}
	s, err = a.GetSummary(p, ids[3], "作者")
	testutil.Must(t, err)
	testutil.Must(t, a.RebuildSummary(p, ids[3], s.Snapshot))
	s, err = a.GetSummary(p, ids[3], "作者")
	testutil.Must(t, err)
	if !s.Locked || !s.Stale || s.Text != "留在雾港" {
		t.Error("锁定稿丢失", s)
	}
}

func TestMemoryRestore(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 2)
	ch := testutil.MemoryFinal(t, a, p, ids[0], "还未公开的故事。", store.StoryEntry{Name: "名字"})
	testutil.MemoryFinal(t, a, p, ids[1], "继续写。")
	data, err := shared.BuildArchive(a.Shared, p)
	testutil.Must(t, err)
	copy, err := shared.Restore(a.Shared, data)
	testutil.Must(t, err)
	_, err = a.SaveDraft(copy.ID, ids[0], ch.Version, []store.Block{{ID: store.NewID(), Text: "修改后的正文。"}}, store.NewID())
	testutil.Must(t, err)
	s, err := a.GetSummary(copy.ID, ids[1], "作者")
	testutil.Must(t, err)
	if !s.Stale {
		t.Error("备份未重建依赖关系")
	}
	facts, err := a.FindFacts(p, ids[1], "作者", "名字")
	testutil.Must(t, err)
	if len(facts) != 1 {
		t.Fatal(facts)
	}
	facts[0].Read = ids[1]
	_, err = a.SaveFact(p, facts[0])
	testutil.Must(t, err)
	s, err = a.GetSummary(p, ids[1], "作者")
	testutil.Must(t, err)
	if !s.Stale {
		t.Error("披露点改变未使相关摘要过期")
	}
}

func TestMemorySearch(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 4)
	hero, err := a.SaveCharacter(p, store.StoryEntry{Name: "沈砚", From: ids[0]})
	testutil.Must(t, err)
	ch := testutil.MemoryFinal(t, a, p, ids[0], "他在故乡与故人重逢。秘密。", store.StoryEntry{Name: "在故乡与故人重逢", Read: ids[2], Known: map[string]string{hero.ID: ids[3]}}, store.StoryEntry{Name: "无关事实"})
	testutil.MemoryFinal(t, a, p, ids[3], "重逢时揭秘。", store.StoryEntry{Name: "重逢时揭秘"})
	for _, tc := range []struct {
		who     string
		pos     int
		visible bool
	}{
		{"作者", 0, false}, {"作者", 1, true}, {"读者", 1, false}, {"读者", 2, true}, {hero.ID, 2, false}, {hero.ID, 3, true},
	} {
		got, _, err := memory.LongMemory(a.Memory, p, ids[tc.pos], tc.who, "再会")
		testutil.Must(t, err)
		if strings.Contains(got, "故人") != tc.visible || strings.Contains(got, "揭秘") || strings.Contains(got, "秘密") || strings.Contains(got, "无关") {
			t.Errorf("第%d章 %s %s", tc.pos+1, tc.who, got)
		}
	}
	got, err := ai.StoryContext(a.AI, p, ids[2], "作者")
	testutil.Must(t, err)
	if strings.Contains(got, "无关事实") {
		t.Error("绕过检索直接注入全部事实", got)
	}
	got, scope, err := memory.LongMemory(a.Memory, p, ids[2], "作者", "")
	testutil.Must(t, err)
	if got != "" || scope == "" {
		t.Error("空查询没有区分历史范围")
	}
	_, err = a.SaveDraft(p, ids[0], ch.Version, []store.Block{{ID: store.NewID(), Text: "没有见面。"}}, store.NewID())
	testutil.Must(t, err)
	got, after, err := memory.LongMemory(a.Memory, p, ids[2], "作者", "再会")
	testutil.Must(t, err)
	if got != "" || scope == after {
		t.Error("旧稿仍可检索或旧会话仍有效", got)
	}
}

func TestMemoryUpgrade(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 2)
	ch := testutil.MemoryFinal(t, a, p, ids[0], "故乡")
	testutil.MemoryFinal(t, a, p, ids[1], "渡口")
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	_, err = db.Exec("DROP TABLE IF EXISTS story_dependencies; DROP TRIGGER IF EXISTS story_changed; PRAGMA user_version=1")
	testutil.Must(t, err)
	testutil.Must(t, db.Close())
	delete(a.Store.Books, p)
	_, err = a.SaveDraft(p, ids[0], ch.Version, []store.Block{{ID: store.NewID(), Text: "山路"}}, store.NewID())
	testutil.Must(t, err)
	s, err := a.GetSummary(p, ids[1], "作者")
	testutil.Must(t, err)
	if !s.Stale {
		t.Error("旧库未恢复依赖")
	}
	snapshot, err := store.ReadOnlyDB(filepath.Join(a.Store.Root, p+".db.记忆升级前"))
	testutil.Must(t, err)
	defer snapshot.Close()
	before, err := creation.ChapterRow(snapshot, ids[0])
	testutil.Must(t, err)
	if before.Blocks[0].Text != "故乡" {
		t.Error("升级快照丢失正文")
	}
}

func TestParallelDays(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 3)
	testutil.MemoryFinal(t, a, p, ids[0], "【北境】第十二天，渡河。", store.StoryEntry{Name: "【北境】第十二天"})
	testutil.MemoryFinal(t, a, p, ids[1], "【南城】第六天，开市。", store.StoryEntry{Name: "【南城】第六天"})
	_, err := a.SaveDraft(p, ids[2], 0, []store.Block{{ID: "a", Text: "【南城】第七天。"}, {ID: "b", Text: "【北境】第十天。"}, {ID: "c", Text: "【南城】第六天。"}}, store.NewID())
	testutil.Must(t, err)
	issues, err := a.ReviewMemory(p, ids[2], "作者")
	testutil.Must(t, err)
	if len(issues) != 2 || issues[0].Block != "b" || issues[1].Block != "c" || len(issues[1].Evidence) != 1 || issues[1].Evidence[0].Block != "a" {
		t.Fatal(issues)
	}
}

func TestMemoryTimeline(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 3)
	first := testutil.MemoryFinal(t, a, p, ids[0], "第十二天，沈砚来到雾港。", store.StoryEntry{Name: "第十二天，沈砚来到雾港"})
	current, err := a.SaveDraft(p, ids[1], 0, []store.Block{{ID: store.NewID(), Text: "第九天，他继续向前。"}}, store.NewID())
	testutil.Must(t, err)
	testutil.MemoryFinal(t, a, p, ids[2], "第三十天，归来。", store.StoryEntry{Name: "第三十天，归来"})
	issues, err := a.ReviewMemory(p, ids[1], "作者")
	testutil.Must(t, err)
	if len(issues) != 1 || issues[0].Block != current.Blocks[0].ID || !strings.Contains(issues[0].Reason, "时间") {
		t.Fatal(issues)
	}
	if len(issues[0].Evidence) != 1 || issues[0].Evidence[0].Text != first.Blocks[0].Text {
		t.Error("缺少原文依据", issues)
	}
	hidden, err := a.ReviewMemory(p, ids[1], "读者")
	testutil.Must(t, err)
	if len(hidden) != 0 {
		t.Error(hidden)
	}
	ev, err := a.GetEvidence(p, ids[1], "作者", issues[0].Entry)
	testutil.Must(t, err)
	if ev.Revision != first.RevisionID || ev.Block != first.Blocks[0].ID {
		t.Error(ev)
	}
}

func TestMemoryClue(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 3)
	clue, err := a.SaveClue(p, store.StoryEntry{Name: "蜡封", From: ids[0], Due: ids[1]})
	testutil.Must(t, err)
	if clue.Phase != "埋设" {
		t.Error("新伏笔没有默认进度", clue)
	}
	if _, err = a.MoveSection(p, ids[1], -1); err == nil {
		t.Fatal("允许计划早于埋设")
	}
	if _, err = a.SaveClue(p, store.StoryEntry{Name: "断剑", From: ids[1], Due: ids[0]}); err == nil {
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
		testutil.Must(t, err)
		if len(issues) != tc.count || tc.count == 1 && (issues[0].Entry != clue.ID || !strings.Contains(issues[0].Reason, "逾期")) {
			t.Errorf("伏笔提示 %s %s %v", tc.chapter, tc.observer, issues)
		}
	}
	clue.Phase, clue.From = "推进", ids[1]
	_, err = a.SaveClue(p, clue)
	testutil.Must(t, err)
	clue.Phase, clue.From = "回收", ids[2]
	_, err = a.SaveClue(p, clue)
	testutil.Must(t, err)
	if _, err = a.MoveSection(p, ids[2], -1); err == nil {
		t.Fatal("回收章移到了推进章之前")
	}
	issues, err := a.ReviewMemory(p, ids[2], "作者")
	testutil.Must(t, err)
	if len(issues) != 0 {
		t.Error("回收后仍在提醒", issues)
	}
}
