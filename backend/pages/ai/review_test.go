package ai_test

import (
	"encoding/json"
	"slices"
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

func TestOutlineContext(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 5)
	for i, text := range []string{"更早的旧事", "找到船票", "灯塔熄灭", "追查船夫", "未来的秘密"} {
		_, err := a.SaveSection(p, creation.Section{ID: ids[i], Title: "雾港", Outline: text})
		testutil.Must(t, err)
	}
	q := models.AIRequest{ProjectID: p, ChapterID: ids[3], Task: "大纲规划", Observer: "作者", Limit: 512}
	for _, provider := range []models.Provider{{}, {Channel: "local", Model: "heartpen-qwen"}} {
		msg, err := ai.Prompt(a.AI, q, provider)
		testutil.Must(t, err)
		if !strings.Contains(msg, "找到船票") || strings.Index(msg, "灯塔熄灭") < strings.Index(msg, "找到船票") || strings.Contains(msg, "未来的秘密") || strings.Contains(msg, "更早的旧事") {
			t.Fatal(msg)
		}
	}
	q.SkipPlan = true
	msg, err := ai.Prompt(a.AI, q, models.Provider{})
	testutil.Must(t, err)
	if strings.Contains(msg, "灯塔熄灭") || strings.Contains(msg, "追查船夫") {
		t.Fatal(msg)
	}
}

func TestOutlineProgress(t *testing.T) {
	a, p, _ := testutil.StoryFixture(t, 1)
	got, err := a.CheckOutline(p, []creation.Section{
		{Title: "起疑", Outline: "船长发现失踪的渡船线索，决定进行调查。"},
		{Title: "迷雾", Outline: "船长和调查组进行深入调查，揭示失踪的真相！"},
		{Title: "重访", Outline: "沈砚未能揭开真相。"},
		{Title: "暗格", Outline: "解开谜团后，阿砚烧掉了密信。"},
	})
	testutil.Must(t, err)
	if len(got) != 2 || got[0].Line != 0 || got[1].Line != 1 || got[0].Source != "剧情推进" || !strings.Contains(got[1].Text, "揭示失踪的真相") {
		t.Fatal(got)
	}
}

func TestOutlineReview(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 2)
	_, err := a.SaveCharacter(p, store.StoryEntry{Name: "沈砚", Alias: "阿砚", Detail: "行为底线：绝不弃船", From: ids[0]})
	testutil.Must(t, err)
	_, err = a.SaveSection(p, creation.Section{ID: ids[1], Title: "追踪", Outline: "船夫冒雨潜入码头，发现船票被换成了白纸。"})
	testutil.Must(t, err)
	testutil.MemoryFinal(t, a, p, ids[1], "【北境】第十天。", store.StoryEntry{Name: "【北境】第十天"})
	chapters := []creation.Section{
		{Title: "旧案", Outline: "船夫冒雨潜入码头，发现船票被换成白纸。"},
		{Title: "水路", Outline: "【北境】第九天，阿砚竟然弃船，解开谜团。"},
		{Title: "密室", Outline: "【南城】第二天，沈砚没有弃船。重返密室后解开谜团！"},
		{Title: "密室", Outline: "【南城】第一天，守卫放走证人。"},
	}
	got, err := a.CheckOutline(p, chapters)
	testutil.Must(t, err)
	for _, want := range []ai.PassageMatch{
		{Line: 0, Source: "情节相似", Text: "追踪"},
		{Line: 1, Source: "人物行为", Text: "沈砚"},
		{Line: 1, Source: "剧情推进", Text: "解开谜团"},
		{Line: 1, Source: "时间线", Text: "第 10 天"},
		{Line: 2, Source: "收尾重复", Text: "解开谜团"},
		{Line: 3, Source: "章名重复", Text: "密室"},
		{Line: 3, Source: "时间线", Text: "前文已到第 2 天"},
	} {
		if !slices.ContainsFunc(got, func(m ai.PassageMatch) bool {
			return m.Line == want.Line && m.Source == want.Source && strings.Contains(m.Text, want.Text)
		}) {
			t.Fatal(want, got)
		}
	}
	if len(got) != 7 {
		t.Fatal(got)
	}
	got, err = a.CheckOutline(p, chapters[2:3])
	testutil.Must(t, err)
	if len(got) != 0 {
		t.Fatal(got)
	}
	if _, err = a.CheckOutline(p, make([]creation.Section, 31)); err == nil {
		t.Fatal("检查超过三十章")
	}
}

func TestStoryContinuity(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 2)
	hero, err := a.SaveCharacter(p, store.StoryEntry{Name: "沈砚", Alias: "阿砚", From: ids[0]})
	testutil.Must(t, err)
	skill, err := a.SaveWorldEntry(p, store.StoryEntry{Name: "听火诀", Kind: "技能", From: ids[0]})
	testutil.Must(t, err)
	_, err = a.SaveRelation(p, store.StoryEntry{Name: "习得", Left: hero.ID, Right: skill.ID, From: ids[0], Except: "回忆"})
	testutil.Must(t, err)
	cause, err := a.SaveEvent(p, store.StoryEntry{Name: "灯塔熄灭", From: ids[0]})
	testutil.Must(t, err)
	effect, err := a.SaveEvent(p, store.StoryEntry{Name: "渡船触礁", From: ids[0]})
	testutil.Must(t, err)
	_, err = a.SaveRelation(p, store.StoryEntry{Name: "导致", Left: cause.ID, Right: effect.ID, From: ids[0]})
	testutil.Must(t, err)
	for _, clue := range []store.StoryEntry{
		{Name: "铜钥匙", From: ids[0], Due: ids[0]},
		{Name: "暗号", From: ids[0], Due: ids[1]},
		{Name: "断剑", From: ids[0], Due: ids[1], Phase: "回收"},
		{Name: "旧信", From: ids[0], Due: ids[1], Phase: "放弃"},
	} {
		phase := clue.Phase
		clue.Phase = "埋设"
		clue, err = a.SaveClue(p, clue)
		testutil.Must(t, err)
		if phase != "" {
			clue.From, clue.Phase = ids[1], phase
			_, err = a.SaveClue(p, clue)
			testutil.Must(t, err)
		}
	}
	first := "渡船触礁，阿砚首次学会听火诀。"
	second := "灯塔熄灭，船夫用铜钥匙开门。"
	chapters := []creation.Section{{Title: "夜航", Outline: first}, {Title: "长夜", Outline: second}}
	got, err := a.CheckOutline(p, chapters)
	testutil.Must(t, err)
	for word, line := range map[string]int{"灯塔熄灭": 0, "听火诀": 0, "铜钥匙": 1, "暗号": -1} {
		if !slices.ContainsFunc(got, func(m ai.PassageMatch) bool { return m.Line == line && strings.Contains(m.Text, word) }) {
			t.Fatal(word, got)
		}
	}
	if len(got) != 4 {
		t.Fatal(got)
	}
	chapters[0].Outline = "灯塔熄灭，沈砚回忆往事。"
	chapters[1].Outline = "渡船触礁，回忆中阿砚首次学会听火诀。"
	got, err = a.CheckOutline(p, chapters)
	testutil.Must(t, err)
	if len(got) != 2 || got[0].Source != "伏笔" || got[1].Source != "伏笔" {
		t.Fatal(got)
	}
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Request: models.AIRequest{ProjectID: p, ChapterID: ids[1], Task: "续写", Observer: "作者"}, Text: "灯塔熄灭。\n" + first + "\n" + second, Rejected: []int{0}}
	raw, _ := json.Marshal(r)
	_, err = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, ids[1], string(raw))
	testutil.Must(t, err)
	report, err := a.CheckContinuation(p, r.ID)
	testutil.Must(t, err)
	_, err = a.SaveDraft(p, ids[1], 0, []store.Block{{ID: "a", Text: first}, {ID: "b", Text: second}}, store.NewID())
	testutil.Must(t, err)
	issues, err := a.ReviewMemory(p, ids[1], "作者")
	testutil.Must(t, err)
	for _, source := range []string{"事件因果", "人物成长"} {
		if !slices.ContainsFunc(issues, func(i memory.StoryIssue) bool { return i.Category == source && i.Block == "a" }) {
			t.Fatal(issues)
		}
		if !slices.ContainsFunc(report.Reminders, func(m ai.PassageMatch) bool { return m.Source == source && m.Line == 1 }) {
			t.Fatal(report.Reminders)
		}
	}
}

func TestOutlineClueSchedule(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 2)
	clue, err := a.SaveClue(p, store.StoryEntry{Name: "旧铜锁", From: ids[0], Due: ids[0]})
	testutil.Must(t, err)
	clue.From, clue.Phase = ids[1], "推进"
	clue, err = a.SaveClue(p, clue)
	testutil.Must(t, err)
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Request: models.AIRequest{ProjectID: p, ChapterID: ids[1], Observer: "作者", Task: "大纲规划"}, Text: "寻人｜登船"}
	raw, _ := json.Marshal(r)
	_, err = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, ids[1], string(raw))
	testutil.Must(t, err)
	draft := creation.OutlineDraft{Summary: "雾港", Chapters: []creation.Section{{Title: "寻人", Outline: "船夫登船"}, {Title: "重逢", Outline: "铜锁落入湖中"}}}
	check := func() string {
		found, err := a.CheckOutline(p, draft.Chapters)
		testutil.Must(t, err)
		if len(found) != 1 || found[0].ClueKey == "" {
			t.Fatal(found)
		}
		return found[0].ClueKey
	}
	key := check()
	op := store.NewID()
	draft.ClueDue = map[string]int{key: 3}
	if a.ApplyOutline(p, r.ID, 0, draft, op, "") == nil {
		t.Fatal("接受不存在的目标章")
	}
	clue.Detail = "船夫的信物"
	_, err = a.SaveClue(p, clue)
	testutil.Must(t, err)
	draft.ClueDue[key] = 2
	if a.ApplyOutline(p, r.ID, 0, draft, op, "") == nil {
		t.Fatal("覆盖已变化的伏笔")
	}
	sections, err := a.ListSections(p)
	testutil.Must(t, err)
	plans, err := a.ListPlans(p)
	testutil.Must(t, err)
	if len(sections) != 2 || plans["总纲"] != "" {
		t.Fatal(sections, plans)
	}
	draft.ClueDue = map[string]int{check(): 2}
	testutil.Must(t, a.ApplyOutline(p, r.ID, 0, draft, op, ""))
	testutil.Must(t, a.ApplyOutline(p, r.ID, 0, draft, op, ""))
	sections, err = a.ListSections(p)
	testutil.Must(t, err)
	if len(sections) != 4 {
		t.Fatal(sections)
	}
	for _, s := range sections {
		clues, err := a.ListClues(p, s.ID, "作者")
		testutil.Must(t, err)
		if len(clues) != 1 {
			t.Fatal(clues)
		}
		if s.ID == ids[0] {
			if clues[0].Due != ids[0] || clues[0].Phase != "埋设" {
				t.Fatal(clues)
			}
		} else if clues[0].Due != sections[3].ID || clues[0].Phase != "推进" || clues[0].Detail != "船夫的信物" {
			t.Fatal(clues)
		}
	}
}

func TestOutlineProposal(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 1)
	testutil.Must(t, a.SavePlan(p, "总纲", "旧主线"))
	q := models.AIRequest{ProjectID: p, ChapterID: ids[0], Task: "大纲规划", Observer: "作者", Text: "海上追凶", Limit: 500}
	msg, err := ai.Prompt(a.AI, q, models.Provider{})
	testutil.Must(t, err)
	if !strings.Contains(msg, "旧主线") || !strings.Contains(msg, "章名") {
		t.Fatal(msg)
	}
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Request: q, Text: "总纲｜新主线\n雾港｜船票不翼而飞\n灯塔｜追查失踪者"}
	raw, _ := json.Marshal(r)
	_, err = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, ids[0], string(raw))
	testutil.Must(t, err)
	draft := creation.OutlineDraft{Summary: "新主线", Volume: "第二卷/远航", Chapters: []creation.Section{{Title: "雾港", Outline: "船票不翼而飞"}, {Title: "灯塔"}}}
	op := store.NewID()
	if a.ApplyOutline(p, r.ID, 0, draft, op, "") == nil {
		t.Fatal("接受空章纲")
	}
	plans, err := a.ListPlans(p)
	testutil.Must(t, err)
	sections, err := a.ListSections(p)
	testutil.Must(t, err)
	if plans["总纲"] != "旧主线" || len(sections) != 1 {
		t.Fatal("失败后仍写入部分规划")
	}
	draft.Chapters[1].Outline = "追查失踪者"
	testutil.Must(t, a.ApplyOutline(p, r.ID, 0, draft, op, ""))
	testutil.Must(t, a.ApplyOutline(p, r.ID, 0, draft, op, ""))
	if a.ApplyOutline(p, r.ID, 0, draft, store.NewID(), "") == nil {
		t.Fatal("同一稿可重复采纳")
	}
	plans, err = a.ListPlans(p)
	testutil.Must(t, err)
	sections, err = a.ListSections(p)
	testutil.Must(t, err)
	if plans["总纲"] != "旧主线\n新主线" || len(sections) != 3 || sections[0].ID != ids[0] || sections[1].Volume != draft.Volume || sections[2].Outline != "追查失踪者" {
		t.Fatal(plans, sections)
	}
}

func TestContinuationRules(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 3)
	_, err := a.SaveCharacter(p, store.StoryEntry{Name: "沈砚", Alias: "阿砚", Detail: "生性谨慎。\n行为底线：绝不说谎、不弃船", From: ids[0]})
	testutil.Must(t, err)
	for _, clue := range []store.StoryEntry{
		{Name: "蜡封", From: ids[0], Due: ids[1]},
		{Name: "暗号", From: ids[0], Due: ids[0]},
		{Name: "未来密信", From: ids[0], Due: ids[2]},
	} {
		_, err = a.SaveClue(p, clue)
		testutil.Must(t, err)
	}
	testutil.MemoryFinal(t, a, p, ids[0], "【北境】第十天。", store.StoryEntry{Name: "【北境】第十天"})
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Request: models.AIRequest{ProjectID: p, ChapterID: ids[1], Task: "续写", Observer: "作者"},
		Text: "沈砚没有说谎。\n沈砚弃船，交出暗号。\n阿砚竟然说谎。\n【南城】第三天。\n【北境】第九天，拆开蜡封。", Rejected: []int{1}}
	raw, _ := json.Marshal(r)
	_, err = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, ids[1], string(raw))
	testutil.Must(t, err)
	got, err := a.CheckContinuation(p, r.ID)
	testutil.Must(t, err)
	if len(got.Reminders) != 4 {
		t.Fatal(got.Reminders)
	}
	for word, line := range map[string]int{"说谎": 2, "时间倒退": 4, "蜡封": 4, "暗号": -1} {
		if !slices.ContainsFunc(got.Reminders, func(m ai.PassageMatch) bool { return m.Line == line && strings.Contains(m.Text, word) }) {
			t.Fatal(word, got.Reminders)
		}
	}
	// 在章中插入“第十五天”会令原有第十二天倒退，提示应落在引起变化的候选段。
	ch, err := a.SaveDraft(p, ids[1], 0, []store.Block{{ID: "a", Text: "出发。"}, {ID: "b", Text: "【北境】第十二天，沈砚弃船。"}}, store.NewID())
	testutil.Must(t, err)
	r.Request.Version = ch.Version
	r.Request.Selection = &models.AISelection{First: "a", Last: "a", To: 3, Text: "出发。"}
	r.Text = "沿河而下。\n已拒绝。\n【北境】第十五天。"
	raw, _ = json.Marshal(r)
	_, err = db.Exec("UPDATE ai_runs SET data=? WHERE id=?", string(raw), r.ID)
	testutil.Must(t, err)
	got, err = a.CheckContinuation(p, r.ID)
	testutil.Must(t, err)
	if !slices.ContainsFunc(got.Reminders, func(m ai.PassageMatch) bool { return m.Source == "时间线" && m.Line == 2 }) || slices.ContainsFunc(got.Reminders, func(m ai.PassageMatch) bool { return m.Source == "人物行为" }) {
		t.Fatal(got.Reminders)
	}
	issues, err := a.ReviewMemory(p, ids[1], "作者")
	testutil.Must(t, err)
	if !slices.ContainsFunc(issues, func(i memory.StoryIssue) bool { return i.Category == "人物行为" && i.Block == "b" }) {
		t.Fatal(issues)
	}
}

func TestContinuationReview(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 4)
	testutil.Must(t, a.SavePlan(p, "场景/"+ids[2], "场景甲\n- [x] 已完成\n- [ ] 检查船舱\n- [ ] 雾港今日封渡"))
	testutil.MemoryFinal(t, a, p, ids[0], "雾港今日封渡。")
	testutil.MemoryFinal(t, a, p, ids[1], "在灯芯下找到船票。")
	testutil.MemoryFinal(t, a, p, ids[3], "明日有人来接应。")
	_, err := a.SaveSection(p, creation.Section{ID: ids[2], Title: "渡口", Outline: "拿船票去渡口寻找船夫。检查船舱。"})
	testutil.Must(t, err)
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Text: "沈砚从灯芯下找到船票。\n雾港今日封渡。\n明日有人来接应。\n检查船舱。", Rejected: []int{1}, Request: models.AIRequest{ProjectID: p, ChapterID: ids[2], Observer: "作者", Task: "续写"}}
	raw, _ := json.Marshal(r)
	_, err = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, ids[2], string(raw))
	testutil.Must(t, err)
	report, err := a.CheckContinuation(p, r.ID)
	testutil.Must(t, err)
	if len(report.Tasks) != 2 || report.Tasks[0].Line != 3 || report.Tasks[1].Line != -1 {
		t.Fatal(report.Tasks)
	}
	if len(report.Repeats) != 1 || report.Repeats[0].Line != 0 || len(report.Outline) != 2 || report.Outline[0].Line != -1 || report.Outline[1].Line != 3 {
		t.Fatal(report)
	}
	_, err = db.Exec("UPDATE summaries SET stale=1 WHERE chapter=?", ids[1])
	testutil.Must(t, err)
	report, err = a.CheckContinuation(p, r.ID)
	testutil.Must(t, err)
	if len(report.Repeats) != 0 {
		t.Fatal("引用了过期摘要", report)
	}
}

func TestAIChangeRestore(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	old, e := a.CreateRevision(p, c[0], 0, []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "乙"}, {ID: "c", Text: "丙"}}, store.NewID())
	testutil.Must(t, e)
	db, e := a.Store.Project(p)
	testutil.Must(t, e)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Text: "序\n甲\n乙改\n丙", Request: models.AIRequest{ProjectID: p, ChapterID: old.ID, Observer: "作者", Task: "改写", Version: old.Version, Selection: &models.AISelection{First: "a", Last: "c", To: 1, Text: "甲\n乙\n丙"}}}
	raw, e := json.Marshal(r)
	testutil.Must(t, e)
	_, e = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, old.ID, string(raw))
	testutil.Must(t, e)
	now, e := a.ApplyChange(p, r.ID, old.Version, []int{0, 1, 2, 3}, store.NewID())
	testutil.Must(t, e)
	got, e := a.RestoreRevision(p, c[0], now.Version, old.RevisionID, []int{1}, store.NewID())
	testutil.Must(t, e)
	if got.Blocks[0].Text != "序" || !slices.Equal(got.Blocks[1:], old.Blocks) {
		t.Fatal(got.Blocks)
	}
}

func TestBlankContinuationKeepsFinal(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 1)
	ch := testutil.MemoryFinal(t, a, p, ids[0], "风起。")
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Text: "雨落。\n\n　\u200b\n天晴。", Request: models.AIRequest{ProjectID: p, ChapterID: ch.ID, Version: ch.Version, Observer: "作者", Task: "续写"}}
	raw, err := json.Marshal(r)
	testutil.Must(t, err)
	_, err = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, ch.ID, string(raw))
	testutil.Must(t, err)
	for _, pick := range [][]int{{1}, {2}, {1, 2}} {
		if _, err = a.ApplyChange(p, r.ID, ch.Version, pick, store.NewID()); err == nil {
			t.Fatal("空白续写被采纳", pick)
		}
	}
	current, err := a.ReadChapter(p, ch.ID)
	testutil.Must(t, err)
	s, err := a.GetSummary(p, ch.ID, "作者")
	testutil.Must(t, err)
	if current.Version != ch.Version || !slices.Equal(ch.Blocks, current.Blocks) || s.Current != ch.RevisionID || s.Stale {
		t.Fatal("定稿或摘要被改动", current, s)
	}
	got, err := a.ApplyChange(p, r.ID, ch.Version, []int{0, 1, 3}, store.NewID())
	testutil.Must(t, err)
	if len(got.Blocks) != 4 || got.Blocks[2].Text != "" || got.Blocks[3].Text != "天晴。" {
		t.Fatal("续写排版丢失", got.Blocks)
	}
}

func TestBlankParagraphProtection(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	old, err := a.SaveDraft(p, c[0], 0, []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "重要原文"}, {ID: "c", Text: "丙"}}, store.NewID())
	testutil.Must(t, err)
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Text: "改甲\r\n　 \t\r\n改丙", Request: models.AIRequest{ProjectID: p, ChapterID: old.ID, Observer: "作者", Task: "改写", Version: old.Version, Selection: &models.AISelection{First: "a", Last: "c", To: 1, Text: "甲\n重要原文\n丙"}}}
	raw, err := json.Marshal(r)
	testutil.Must(t, err)
	_, err = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, old.ID, string(raw))
	testutil.Must(t, err)
	for _, selected := range [][]int{{1}, {0, 1, 2}} {
		if _, err := a.ApplyChange(p, r.ID, old.Version, selected, store.NewID()); err == nil {
			t.Fatal("允许用空白覆盖原段", selected)
		}
	}
	current, err := a.ReadChapter(p, c[0])
	testutil.Must(t, err)
	if current.Version != old.Version || !slices.Equal(current.Blocks, old.Blocks) {
		t.Fatal("拒绝后原稿发生变化", current)
	}
	got, err := a.ApplyChange(p, r.ID, old.Version, []int{0, 2}, store.NewID())
	testutil.Must(t, err)
	if got.Blocks[0].Text != "改甲" || got.Blocks[1] != old.Blocks[1] || got.Blocks[2].Text != "改丙" {
		t.Fatal(got.Blocks)
	}
}

func TestInvisibleCandidate(t *testing.T) {
	ch := creation.Chapter{Blocks: []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "原文"}, {ID: "c", Text: "丙"}}}
	r := ai.AIRun{Status: "completed", Request: models.AIRequest{Task: "润色", Selection: &models.AISelection{First: "a", Last: "c", To: 1, Text: "甲\n原文\n丙"}}}
	for _, hidden := range []string{"\u200b", " \u200d\ufeff", "\u2060\u200c\ufe0f"} {
		r.Text = "改甲\n" + hidden + "\n改丙"
		for _, pick := range [][]int{{1}, {0, 1, 2}} {
			if _, err := ai.CandidateBlocks(r, ch, pick); err == nil {
				t.Errorf("不可见候选 %q 覆盖了原文", hidden)
			}
		}
		r.Text = hidden
		if _, err := ai.CandidateBlocks(r, ch, []int{0}); err == nil {
			t.Errorf("整稿只含不可见字符 %q", hidden)
		}
	}
}

func TestAIChangeIdentity(t *testing.T) {
	orig := []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "乙"}, {ID: "c", Text: "丙"}}
	for text, want := range map[string][]string{"乙\n甲\n丙": {"b", "a", "c"}, "新一\n新二\n丙": {"", "", "c"}, "乙\n丙": {"b", "c"}, "序\n甲\n甲\n乙改\n丙": {"", "", "", "", "c"}} {
		r := ai.AIRun{Status: "completed", Text: text, Request: models.AIRequest{Task: "润色", Selection: &models.AISelection{First: "a", Last: "c", To: 1, Text: "甲\n乙\n丙"}}}
		var indices []int
		for i := range want {
			indices = append(indices, i)
		}
		got, e := ai.CandidateBlocks(r, creation.Chapter{Blocks: slices.Clone(orig)}, indices)
		testutil.Must(t, e)
		for i, id := range want {
			if id != "" && got[i].ID != id || id == "" && slices.Contains([]string{"a", "b", "c"}, got[i].ID) {
				t.Errorf("%s 段落错位 %v", text, got)
			}
		}
		back := ai.InverseEdit(orig, got, got)
		if back.Conflict != "" || !slices.Equal(back.Blocks, orig) {
			t.Errorf("无法撤销 %s %v", text, back)
		}
	}
}

func TestRejectCandidate(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 1)
	db, e := a.Store.Project(p)
	testutil.Must(t, e)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Text: "甲\n乙", Request: models.AIRequest{ProjectID: p, ChapterID: ids[0], Observer: "作者", Task: "续写"}}
	raw, e := json.Marshal(r)
	testutil.Must(t, e)
	_, e = db.Exec("INSERT INTO ai_runs(id,thread,chapter,data) VALUES(?,?,?,?)", r.ID, store.NewID(), ids[0], string(raw))
	testutil.Must(t, e)
	if e = a.RejectCandidate(p, r.ID, []int{0, 2}); e == nil {
		t.Fatal("接受无效段落")
	}
	testutil.Must(t, a.RejectCandidate(p, r.ID, []int{0}))
	testutil.Must(t, a.RejectCandidate(p, r.ID, []int{0}))
	if _, e = a.ApplyChange(p, r.ID, 0, []int{0}, store.NewID()); e == nil {
		t.Fatal("仍可采纳拒绝段")
	}
	rows, e := a.ListCandidates(p, ids[0])
	testutil.Must(t, e)
	if len(rows) != 1 || !slices.Equal(rows[0].Rejected, []int{0}) {
		t.Fatal(rows)
	}
	testutil.Must(t, a.RejectCandidate(p, r.ID, []int{1}))
	rows, e = a.ListCandidates(p, ids[0])
	testutil.Must(t, e)
	if len(rows) != 0 {
		t.Fatal("整稿拒绝后仍为待选稿")
	}
	backup, _, e := shared.ExtendedArchive(a.Shared, p)
	testutil.Must(t, e)
	copy, e := shared.Restore(a.Shared, backup)
	testutil.Must(t, e)
	history, e := a.ListThreads(copy.ID)
	testutil.Must(t, e)
	if len(history) != 1 || history[0].Status != "archived" || !slices.Equal(history[0].Rejected, []int{0, 1}) {
		t.Error("恢复时遗失拒绝记录")
	}
	r.ID = store.NewID()
	r.Request.Task = "改写"
	r.Request.Selection = &models.AISelection{Text: "一段"}
	raw, e = json.Marshal(r)
	testutil.Must(t, e)
	_, e = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, ids[0], string(raw))
	testutil.Must(t, e)
	if e = a.RejectCandidate(p, r.ID, []int{0}); e == nil {
		t.Fatal("不能逐段采纳时不应允许部分拒绝")
	}
	c, e := a.ReadChapter(p, ids[0])
	testutil.Must(t, e)
	if c.Version != 0 || c.Blocks[0].Text != "" {
		t.Fatal("影响了手稿")
	}
}

func TestReviewScope(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 1)
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	key := "场景/" + ids[0]
	testutil.Must(t, a.SavePlan(p, key, "雪山"))
	pr, err := a.SaveProvider(models.Provider{Channel: "local", URL: "http://127.0.0.1:18521/v1", Model: "test", Enabled: true, Currency: "CNY"}, "")
	testutil.Must(t, err)
	v, err := a.PreviewContext(models.AIRequest{ProjectID: p, ChapterID: ids[0], Task: "续写", ProviderID: pr.ID, Observer: "作者", Limit: 100})
	testutil.Must(t, err)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Text: "风雪扑面。", Request: v.Request, Scope: v.Scope}
	raw, err := json.Marshal(r)
	testutil.Must(t, err)
	_, err = db.Exec("INSERT INTO ai_runs(id,chapter,data) VALUES(?,?,?)", r.ID, ids[0], string(raw))
	testutil.Must(t, err)
	scope, err := a.PreviewChangeScope(p, r.ID)
	testutil.Must(t, err)
	if scope != "" {
		t.Fatal("规划未变化时误报")
	}
	testutil.Must(t, a.SavePlan(p, key, "海底"))
	if _, err = a.ApplyChange(p, r.ID, 0, []int{0}, store.NewID()); err == nil {
		t.Fatal("规划变化后未确认就采纳了旧稿")
	}
	scope, err = a.PreviewChangeScope(p, r.ID)
	testutil.Must(t, err)
	_, err = a.SaveCharacter(p, store.StoryEntry{Name: "行者", From: ids[0]})
	testutil.Must(t, err)
	if _, err = a.ApplyChangeAt(p, r.ID, 0, []int{0}, store.NewID(), scope); err == nil {
		t.Fatal("人物变化后仍接受旧确认")
	}
	scope, err = a.PreviewChangeScope(p, r.ID)
	testutil.Must(t, err)
	got, err := a.ApplyChangeAt(p, r.ID, 0, []int{0}, store.NewID(), scope)
	testutil.Must(t, err)
	if got.Version != 1 || got.Blocks[len(got.Blocks)-1].Text != r.Text {
		t.Fatal(got)
	}
}

func TestReviewRetryIdentity(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 1)
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	c, err := a.SaveDraft(p, ids[0], 0, []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "乙"}}, store.NewID())
	testutil.Must(t, err)
	for _, task := range []string{"剧情推演", "改写"} {
		r := ai.AIRun{ID: store.NewID(), Status: "completed", Text: "新甲\n新乙", Request: models.AIRequest{ProjectID: p, ChapterID: c.ID, Version: c.Version, Observer: "作者", Task: task, Selection: &models.AISelection{First: "a", Last: "b", To: 1, Text: "甲\n乙"}}}
		raw, err := json.Marshal(r)
		testutil.Must(t, err)
		_, err = db.Exec("INSERT INTO ai_runs(id,data) VALUES(?,?)", r.ID, string(raw))
		testutil.Must(t, err)
		op := store.NewID()
		first, err := a.ApplyChange(p, r.ID, c.Version, []int{0}, op)
		testutil.Must(t, err)
		retry, err := a.ApplyChange(p, r.ID, c.Version, []int{0}, op)
		testutil.Must(t, err)
		if first.Version != retry.Version || first.Outline != retry.Outline {
			t.Fatal("重试重复写入")
		}
		if _, err = a.ApplyChange(p, r.ID, c.Version, []int{1}, op); err == nil {
			t.Error(task, "同一操作号改选其他段仍报告成功")
		}
		if _, err = a.ApplyChange(p, r.ID, c.Version+1, []int{0}, op); err == nil {
			t.Error(task, "同一操作号修改基础版本仍报告成功")
		}
	}
}

func TestUndoDraftEvidence(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 3)
	db, e := a.Store.Project(p)
	testutil.Must(t, e)
	c, e := a.SaveDraft(p, ids[0], 0, []store.Block{{ID: "a", Text: "渡船"}}, store.NewID())
	testutil.Must(t, e)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Text: "青鸾守城", Request: models.AIRequest{ProjectID: p, ChapterID: c.ID, Version: c.Version, Observer: "作者", Task: "改写", Selection: &models.AISelection{First: "a", Last: "a", To: 2, Text: "渡船"}}}
	raw, e := json.Marshal(r)
	testutil.Must(t, e)
	_, e = db.Exec("INSERT INTO ai_runs(id,data) VALUES(?,?)", r.ID, string(raw))
	testutil.Must(t, e)
	c, e = a.ApplyChange(p, r.ID, c.Version, []int{0}, store.NewID())
	testutil.Must(t, e)
	_, e = a.SaveCharacter(p, store.StoryEntry{Name: "青鸾", From: c.ID, Block: c.Blocks[0].ID})
	testutil.Must(t, e)
	next := testutil.MemoryFinal(t, a, p, ids[1], "城门")
	testutil.Must(t, a.SaveSummary(p, memory.StorySummary{Chapter: ids[1], Observer: "读者", Revision: next.RevisionID, Text: "灯下"}))
	testutil.MemoryFinal(t, a, p, ids[2], "远山")
	plan, e := a.PreviewUndoChange(p, r.ID)
	testutil.Must(t, e)
	if plan.Entries != 1 || plan.Summaries != 3 {
		t.Errorf("预览应包含一条记录和三份摘要，实际 %d、%d", plan.Entries, plan.Summaries)
	}
	testutil.SaveAuthorSummary(t, a, p, ids[1], "青鸾守城", true)
	_, e = a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, store.NewID())
	s, err := a.GetSummary(p, ids[1], "作者")
	testutil.Must(t, err)
	if e == nil || !strings.Contains(e.Error(), "REV_CONFLICT") || s.Stale {
		t.Fatal("后章锁定摘要变化后应拒绝旧预览", e, s)
	}
	plan, e = a.PreviewUndoChange(p, r.ID)
	testutil.Must(t, e)
	restored, e := a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, store.NewID())
	testutil.Must(t, e)
	if restored.Blocks[0].Text != "渡船" {
		t.Fatal("未恢复原稿")
	}
	for _, item := range [][2]string{{ids[1], "作者"}, {ids[1], "读者"}, {ids[2], "作者"}} {
		summary, e := a.GetSummary(p, item[0], item[1])
		testutil.Must(t, e)
		if !summary.Stale {
			t.Fatal("撤销后仍在使用旧摘要", summary)
		}
	}
	s, e = a.GetSummary(p, ids[1], "作者")
	testutil.Must(t, e)
	if !s.Locked || s.Text != "青鸾守城" {
		t.Fatal("锁定摘要被覆盖", s)
	}

}

func TestUndoAfterEdit(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 1)
	db, e := a.Store.Project(p)
	testutil.Must(t, e)
	c, e := a.SaveDraft(p, ids[0], 0, []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "乙"}, {ID: "c", Text: "丙"}}, store.NewID())
	testutil.Must(t, e)
	r := ai.AIRun{ID: store.NewID(), Status: "completed", Text: "新甲\n新乙\n新丙", Request: models.AIRequest{ProjectID: p, ChapterID: c.ID, Version: c.Version, Observer: "作者", Task: "改写", Selection: &models.AISelection{First: "a", Last: "c", To: 1, Text: "甲\n乙\n丙"}}}
	raw, e := json.Marshal(r)
	testutil.Must(t, e)
	_, e = db.Exec("INSERT INTO ai_runs(id,data) VALUES(?,?)", r.ID, string(raw))
	testutil.Must(t, e)
	c, e = a.ApplyChange(p, r.ID, c.Version, []int{2, 0}, store.NewID())
	testutil.Must(t, e)
	checkAccepted := func() {
		t.Helper()
		run, err := a.GetRun(p, r.ID)
		testutil.Must(t, err)
		if !slices.Equal(run.Accepted, []int{0, 2}) {
			t.Fatalf("未保留按原文顺序采纳的首尾两段，得到 %v", run.Accepted)
		}
	}
	checkAccepted()
	c.Blocks[1].Text = "手改"
	c, e = a.SaveDraft(p, c.ID, c.Version, c.Blocks, store.NewID())
	testutil.Must(t, e)
	plan, e := a.PreviewUndoChange(p, r.ID)
	testutil.Must(t, e)
	if plan.Version != c.Version || plan.Conflict != "" || len(plan.Changes) != 2 || plan.Changes[1].Number != 3 || plan.Changes[0].Restore[0].Text != "甲" {
		t.Fatal(plan)
	}
	if _, e = a.UndoChange(p, r.ID, store.NewID()); e == nil {
		t.Fatal("已有手改时旧接口不可跳过确认")
	}
	c.Blocks[2].Text = "手改丙"
	c, e = a.SaveDraft(p, c.ID, c.Version, c.Blocks, store.NewID())
	testutil.Must(t, e)
	conflict, e := a.PreviewUndoChange(p, r.ID)
	testutil.Must(t, e)
	if conflict.Conflict == "" {
		t.Fatal("未标出手改冲突")
	}
	if _, e = a.UndoChangeAt(p, r.ID, c.Version, conflict.Snapshot, store.NewID()); e == nil {
		t.Fatal("撤销覆盖冲突")
	}
	c, e = a.ReadChapter(p, c.ID)
	testutil.Must(t, e)
	if c.Blocks[0].Text != "新甲" || c.Blocks[2].Text != "手改丙" {
		t.Fatal("冲突导致部分撤销")
	}
	c.Blocks[2].Text = "新丙"
	c, e = a.SaveDraft(p, c.ID, c.Version, c.Blocks, store.NewID())
	testutil.Must(t, e)
	if _, e = a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, store.NewID()); e == nil {
		t.Fatal("未拒绝过期预览")
	}
	c, e = a.FinalizeChapter(p, memory.StoryFinal{Chapter: c.ID, Version: c.Version, Operation: store.NewID(), Facts: []store.StoryEntry{{Name: "新甲", Block: "a"}}})
	testutil.Must(t, e)
	plan, e = a.PreviewUndoChange(p, r.ID)
	testutil.Must(t, e)
	if plan.Entries != 1 || plan.Summaries < 1 {
		t.Fatal("缺少定稿影响", plan)
	}
	_, e = db.Exec("UPDATE ai_runs SET data=json_set(data,'$.request.observer','读者') WHERE id=?", r.ID)
	testutil.Must(t, e)
	hidden, e := a.PreviewUndoChange(p, r.ID)
	testutil.Must(t, e)
	if hidden.Entries != 0 || hidden.Summaries != 0 {
		t.Fatal("受限视角泄露未披露的记录数量")
	}
	_, e = db.Exec("UPDATE ai_runs SET data=json_set(data,'$.request.observer','作者') WHERE id=?", r.ID)
	testutil.Must(t, e)
	testutil.SaveAuthorSummary(t, a, p, c.ID, "预览后锁定的摘要", true)
	if _, e = a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, store.NewID()); e == nil {
		t.Fatal("正文不变但摘要已修改，撤销未重新确认")
	}
	plan, e = a.PreviewUndoChange(p, r.ID)
	testutil.Must(t, e)
	_, e = db.Exec("UPDATE story_entries SET body=json_set(body,'$.name','改后事实') WHERE revision=?", c.RevisionID)
	testutil.Must(t, e)
	if _, e = a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, store.NewID()); e == nil {
		t.Fatal("关联事实发生变化仍允许撤销")
	}
	testutil.SaveAuthorSummary(t, a, p, c.ID, "重新确认", true)
	plan, e = a.PreviewUndoChange(p, r.ID)
	testutil.Must(t, e)
	op := store.NewID()
	got, e := a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, op)
	testutil.Must(t, e)
	checkAccepted()
	if !slices.Equal(got.Blocks, []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "手改"}, {ID: "c", Text: "丙"}}) {
		t.Fatal(got)
	}
	retry, e := a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, op)
	testutil.Must(t, e)
	if retry.Version != got.Version || got.Version != c.Version+1 {
		t.Fatal("撤销未保持幂等")
	}
	history, e := a.ListRevisions(p, c.ID)
	testutil.Must(t, e)
	if len(history) < 3 || history[0].Source != "撤销 AI 采纳" || history[1].Version != c.Version {
		t.Fatal(history)
	}
	s, e := a.GetSummary(p, c.ID, "作者")
	testutil.Must(t, e)
	if !s.Stale {
		t.Fatal("未使旧摘要过期")
	}
}

func TestUndoStructure(t *testing.T) {
	a, b, c, d := store.Block{ID: "a", Text: "甲"}, store.Block{ID: "b", Text: "乙"}, store.Block{ID: "c", Text: "丙"}, store.Block{ID: "d", Text: "手改"}
	before := []store.Block{a, b}
	added := []store.Block{a, b, c}
	if plan := ai.InverseEdit(before, added, []store.Block{a, b, c, d}); plan.Conflict != "" || !slices.Equal(plan.Blocks, []store.Block{a, b, d}) {
		t.Fatal(plan)
	}
	if plan := ai.InverseEdit(before, added, []store.Block{a, b, {ID: "d", Text: "丙"}}); plan.Conflict == "" {
		t.Fatal("文字相同但段落标识不同")
	}
	if plan := ai.InverseEdit(added, before, []store.Block{d, a, b}); plan.Conflict != "" || !slices.Equal(plan.Blocks, []store.Block{d, a, b, c}) {
		t.Fatal(plan)
	}
	if plan := ai.InverseEdit(added, before, []store.Block{a, b, d}); plan.Conflict == "" {
		t.Fatal("原合段位置已有新内容")
	}
	if plan := ai.InverseEdit(before, added, []store.Block{c}); plan.Conflict == "" {
		t.Fatal("撤销不能使正文没有任何段落")
	}
}
