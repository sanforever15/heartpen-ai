package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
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
	m, err := a.PreviewMerge(p, c[1], second.ID, hero.ID)
	must(t, err)
	if err = a.MergeCharacters(p, c[1], second.ID, hero.ID, "砚", "行者", m.Token); err != nil {
		t.Fatal(err)
	}
	events, err := a.ListEvents(p, c[1], "作者")
	if err != nil || len(events) != 1 || events[0].ID != ev.ID || events[0].People[0] != hero.ID {
		t.Fatal(events, err)
	}
	u, err := a.PreviewUndoMerge(p, hero.ID)
	must(t, err)
	if u.Name != "砚" || u.Chapter != c[1] {
		t.Fatal(u)
	}
	if err = a.UndoMerge(p, hero.ID, u.Token); err != nil {
		t.Fatal(err)
	}
	events, err = a.ListEvents(p, c[1], "作者")
	if err != nil || events[0].People[0] != second.ID {
		t.Fatal(events, err)
	}
	_, err = a.ArchiveCharacter(p, c[1], second.ID)
	must(t, err)
	early, err := a.GetCharacter(p, c[0], "作者", second.ID)
	must(t, err)
	later, err := a.GetCharacter(p, c[1], "作者", second.ID)
	must(t, err)
	if early.Status != "已确认" || later.Status != "归档" {
		t.Fatal(early, later)
	}
}

func TestMergeDisclosure(t *testing.T) {
	a, p, c := storyFixture(t, 4)
	src, e := a.SaveCharacter(p, StoryEntry{Name: "渡客", From: c[0], Read: c[0]})
	must(t, e)
	dst, e := a.SaveCharacter(p, StoryEntry{Name: "萧陌", From: c[0], Read: c[0]})
	must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	must(t, e)
	must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "渡客", "行者", m.Token))
	changed, e := a.GetCharacter(p, c[1], "作者", dst.ID)
	must(t, e)
	changed.Read = c[3]
	_, e = a.SaveCharacter(p, changed)
	must(t, e)
	for i := range c {
		got, e := a.prompt(AIRequest{ProjectID: p, ChapterID: c[i], Version: 0, Observer: "读者", Task: "构思", Text: "下一场怎么写", Limit: 1024}, Provider{})
		must(t, e)
		if strings.Contains(got, "萧陌") != (i == 0 || i == 3) {
			t.Errorf("第%d章请求=%s", i+1, got)
		}
	}
	u, e := a.PreviewUndoMerge(p, dst.ID)
	must(t, e)
	must(t, a.UndoMerge(p, dst.ID, u.Token))
	after, e := a.GetCharacter(p, c[2], "作者", dst.ID)
	must(t, e)
	if after.Alias != "" || after.Detail != "" || after.Read != c[3] {
		t.Fatal("撤销合并后应保留新的披露时间，并移除合并别名", after)
	}
}

func TestMergeHiddenAlias(t *testing.T) {
	a, p, c := storyFixture(t, 3)
	observer, e := a.SaveCharacter(p, StoryEntry{Name: "船夫", From: c[0]})
	must(t, e)
	src, e := a.SaveCharacter(p, StoryEntry{Name: "夜行者", From: c[0], Read: c[2], Known: map[string]string{observer.ID: c[2]}})
	must(t, e)
	dst, e := a.SaveCharacter(p, StoryEntry{Name: "渡客", From: c[0], Read: c[0], Known: map[string]string{observer.ID: c[0]}})
	must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	must(t, e)
	must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "夜行者", "密令", m.Token))
	for _, who := range []string{"作者", "读者", observer.ID} {
		for i, id := range c {
			prompt, e := a.prompt(AIRequest{ProjectID: p, ChapterID: id, Observer: who, Task: "构思", Text: "下一场", Limit: 1024}, Provider{})
			must(t, e)
			want := i == 2 || who == "作者" && i == 1
			if strings.Contains(prompt, "密令") != want || who != "作者" && i < 2 && strings.Contains(prompt, "夜行者") {
				t.Errorf("%s 第 %d 章错误披露 %s", who, i+1, prompt)
			}
		}
	}
}

func TestDraftEvidenceSummary(t *testing.T) {
	a, p, c := storyFixture(t, 3)
	first, e := a.SaveDraft(p, c[0], 0, []Block{{"p", "守城人是青鸾。"}}, newID())
	must(t, e)
	hero, e := a.SaveCharacter(p, StoryEntry{Name: "青鸾", From: c[0], Read: c[0], Block: "p"})
	must(t, e)
	next := memoryFinal(t, a, p, c[1], "来客过桥。")
	must(t, a.SaveSummary(p, StorySummary{Chapter: c[1], Revision: next.RevisionID, Observer: "读者", Text: "青鸾守城"}))
	must(t, a.SaveSummary(p, StorySummary{Chapter: c[1], Revision: next.RevisionID, Observer: "作者", Text: "青鸾守城", Locked: true}))
	_, e = a.SaveDraft(p, c[0], first.Version, []Block{{"p", "城内无人。"}}, newID())
	must(t, e)
	_, e = a.GetCharacter(p, c[2], "读者", hero.ID)
	if e == nil {
		t.Fatal("人物证据未过期")
	}
	locked, e := a.GetSummary(p, c[1], "作者")
	must(t, e)
	if !locked.Stale || !locked.Locked || locked.Text != "青鸾守城" {
		t.Error("锁定摘要应保留并待核对", locked)
	}
	s, e := a.GetSummary(p, c[1], "读者")
	must(t, e)
	got, e := a.prompt(AIRequest{ProjectID: p, ChapterID: c[2], Observer: "读者", Task: "构思", Text: "继续", Limit: 1024}, Provider{})
	must(t, e)
	if !s.Stale || s.Text != "" || strings.Contains(got, "青鸾") {
		t.Errorf("后章摘要过期=%v，读者请求 %s", s.Stale, got)
	}
}
func TestMergeBackdate(t *testing.T) {
	a, p, c := storyFixture(t, 4)
	src, e := a.SaveCharacter(p, StoryEntry{Name: "夜行者", From: c[0], Read: c[3]})
	must(t, e)
	dst, e := a.SaveCharacter(p, StoryEntry{Name: "渡客", From: c[0], Read: c[0], Detail: "白衣"})
	must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	must(t, e)
	must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "夜行者", "密令", m.Token))
	edited, e := a.GetCharacter(p, c[2], "作者", dst.ID)
	must(t, e)
	edited.From = c[0]
	edited.Name = "渡客乙"
	if _, e = a.SaveCharacter(p, edited); e == nil {
		t.Error("允许将合并档案写回合并前")
	}
	u, e := a.PreviewUndoMerge(p, dst.ID)
	must(t, e)
	must(t, a.UndoMerge(p, dst.ID, u.Token))
	got, e := a.prompt(AIRequest{ProjectID: p, ChapterID: c[0], Observer: "读者", Task: "构思", Text: "继续", Limit: 1024}, Provider{})
	must(t, e)
	if strings.Contains(got, "夜行者") || strings.Contains(got, "密令") {
		t.Errorf("撤销后读者请求含合并信息 %s", got)
	}
}

func TestMergeLaterVersion(t *testing.T) {
	a, p, c := storyFixture(t, 4)
	person, e := a.SaveCharacter(p, StoryEntry{Name: "船夫", From: c[0]})
	must(t, e)
	src, e := a.SaveCharacter(p, StoryEntry{Name: "夜行者", From: c[0], Read: c[3], Known: map[string]string{person.ID: c[3]}})
	must(t, e)
	dst, e := a.SaveCharacter(p, StoryEntry{Name: "渡客", Alias: "旅人", Detail: "白衣", From: c[0], Read: c[0], Known: map[string]string{person.ID: c[0]}})
	must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	must(t, e)
	must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "夜行者", "密令", m.Token))
	changed, e := a.GetCharacter(p, c[2], "作者", dst.ID)
	must(t, e)
	changed.From, changed.Name = c[2], "渡客乙"
	_, e = a.SaveCharacter(p, changed)
	must(t, e)
	check := func(book string) {
		t.Helper()
		for _, who := range []string{"读者", person.ID} {
			got, e := a.prompt(AIRequest{ProjectID: book, ChapterID: c[2], Observer: who, Task: "构思", Text: "下一场怎么写", Limit: 1024}, Provider{})
			must(t, e)
			if strings.Contains(got, "夜行者") || strings.Contains(got, "密令") || !strings.Contains(got, "渡客乙") {
				t.Errorf("受限视角包含错误信息 %s", got)
			}
		}
	}
	check(p)
	changed.Detail = "新密令"
	_, e = a.SaveCharacter(p, changed)
	must(t, e)
	backup, e := a.archive(p)
	must(t, e)
	copy, e := a.restore(backup)
	must(t, e)
	check(copy.ID)
	earlier, e := a.GetCharacter(copy.ID, c[1], "作者", dst.ID)
	must(t, e)
	later, e := a.GetCharacter(copy.ID, c[3], "读者", dst.ID)
	must(t, e)
	if earlier.Detail != "密令" || later.Detail != "新密令" || later.Alias != "夜行者" {
		t.Fatal(earlier, later)
	}
	u, e := a.PreviewUndoMerge(copy.ID, dst.ID)
	must(t, e)
	must(t, a.UndoMerge(copy.ID, dst.ID, u.Token))
	check(copy.ID)
	after, e := a.GetCharacter(copy.ID, c[2], "作者", dst.ID)
	must(t, e)
	if after.Alias != "旅人" || after.Detail != "白衣" || after.Name != "渡客乙" {
		t.Fatal("撤销后人物档案错误", after)
	}
}

func TestMergeEditLinks(t *testing.T) {
	a, p, c := storyFixture(t, 4)
	src, err := a.SaveCharacter(p, StoryEntry{Name: "甲", From: c[0], Read: c[3], To: c[2]})
	must(t, err)
	dst, err := a.SaveCharacter(p, StoryEntry{Name: "乙", From: c[0], Read: c[0]})
	must(t, err)
	sect, err := a.SaveWorldEntry(p, StoryEntry{Kind: "宗门", Name: "星海", From: c[0], Read: c[0]})
	must(t, err)
	r, err := a.SaveRelation(p, StoryEntry{Left: src.ID, Right: sect.ID, Name: "归属", From: c[0], Read: c[0], Layer: "势力"})
	must(t, err)
	_, err = a.SaveEvent(p, StoryEntry{Name: "茶会", From: c[0], People: []string{src.ID}})
	must(t, err)
	m, err := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	must(t, err)
	must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "甲", "", m.Token))
	r, err = a.GetRelation(p, c[2], "作者", r.ID)
	must(t, err)
	r.Detail = "受命守山"
	_, err = a.SaveRelation(p, r)
	must(t, err)
	events, err := a.ListEvents(p, c[2], "作者")
	must(t, err)
	ev := events[0]
	ev.From = c[3]
	if _, err = a.SaveEvent(p, ev); err == nil {
		t.Error("允许把合并事件移至原参与人退场之后")
	}
	_, err = a.archive(p)
	must(t, err)
	ev.From = c[2]
	ev.Detail = "重逢"
	_, err = a.SaveEvent(p, ev)
	must(t, err)
	backup, _, err := a.extendedArchive(p)
	must(t, err)
	restored, err := a.restore(backup)
	must(t, err)
	p = restored.ID
	early, err := a.GetRelation(p, c[0], "作者", r.ID)
	must(t, err)
	if early.Left != src.ID {
		t.Error("第1章关系已改为乙，早于第2章合并生效时间")
	}
	req, err := a.prompt(AIRequest{ProjectID: p, ChapterID: c[0], Observer: "读者", Task: "构思", Text: "下一幕", Limit: 1024}, Provider{})
	must(t, err)
	if strings.Contains(req, "受命守山") {
		t.Error("第1章读者提示词出现错误归属", req)
	}
	u, err := a.PreviewUndoMerge(p, dst.ID)
	must(t, err)
	must(t, a.UndoMerge(p, dst.ID, u.Token))
	r.Detail = "旧窗口的关系说明"
	if _, err = a.SaveRelation(p, r); err == nil {
		t.Error("撤销合并后仍可提交旧关系")
	}
	ev.Detail = "旧窗口的事件说明"
	if _, err = a.SaveEvent(p, ev); err == nil {
		t.Error("撤销合并后仍可提交旧事件")
	}
	after, err := a.GetRelation(p, c[2], "作者", r.ID)
	must(t, err)
	if after.Left != src.ID || after.Detail != "受命守山" {
		t.Error("撤销后归属仍属于乙")
	}
	events, err = a.ListEvents(p, c[2], "作者")
	must(t, err)
	if len(events) != 1 || len(events[0].People) != 1 || events[0].People[0] != src.ID || events[0].Detail != "重逢" {
		t.Error("撤销后事件参与者仍为乙")
	}
}
func TestMergeLaterTarget(t *testing.T) {
	a, p, c := storyFixture(t, 2)
	src, err := a.SaveCharacter(p, StoryEntry{Name: "甲", From: c[0]})
	must(t, err)
	dst, err := a.SaveCharacter(p, StoryEntry{Name: "乙", From: c[1]})
	must(t, err)
	other, err := a.SaveCharacter(p, StoryEntry{Name: "丙", From: c[0]})
	must(t, err)
	r, err := a.SaveRelation(p, StoryEntry{Name: "师徒", From: c[0], Left: other.ID, Right: src.ID})
	must(t, err)
	_, err = a.SaveEvent(p, StoryEntry{Name: "茶会", From: c[1], People: []string{src.ID, dst.ID}})
	must(t, err)
	m, err := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	must(t, err)
	must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "甲", "", m.Token))
	r, err = a.GetRelation(p, c[1], "作者", r.ID)
	must(t, err)
	r.Detail = "传剑"
	_, err = a.SaveRelation(p, r)
	must(t, err)
	events, err := a.ListEvents(p, c[1], "作者")
	must(t, err)
	if len(events[0].People) != 1 {
		t.Fatal("合并后参与者重复")
	}
	events[0].People = append(events[0].People, other.ID)
	_, err = a.SaveEvent(p, events[0])
	must(t, err)
	u, err := a.PreviewUndoMerge(p, dst.ID)
	must(t, err)
	must(t, a.UndoMerge(p, dst.ID, u.Token))
	r, err = a.GetRelation(p, c[0], "作者", r.ID)
	must(t, err)
	events, err = a.ListEvents(p, c[1], "作者")
	must(t, err)
	if r.Right != src.ID || r.Detail != "传剑" || len(events[0].People) != 3 {
		t.Fatal(r, events)
	}
}

func TestMergeExistingAffiliations(t *testing.T) {
	a, p, c := storyFixture(t, 2)
	var people []string
	for _, name := range []string{"甲", "乙"} {
		person, err := a.SaveCharacter(p, StoryEntry{Name: name, From: c[0]})
		must(t, err)
		people = append(people, person.ID)
		sect, err := a.SaveWorldEntry(p, StoryEntry{Name: name + "门", Kind: "宗门", From: c[0]})
		must(t, err)
		_, err = a.SaveRelation(p, StoryEntry{Name: "归属", Left: person.ID, Right: sect.ID, From: c[0], Layer: "势力"})
		must(t, err)
	}
	m, err := a.PreviewMerge(p, c[1], people[0], people[1])
	must(t, err)
	err = a.MergeCharacters(p, c[1], people[0], people[1], "甲", "", m.Token)
	if err == nil || !strings.Contains(err.Error(), "归属") {
		t.Errorf("未拦截互斥归属 %v", err)
	}
	list, err := a.ListCharacters(p, c[1], "作者")
	must(t, err)
	if len(list) != 2 {
		t.Error("合并失败没有回滚")
	}
}

func affiliationFixture(t *testing.T) (*App, string, []string) {
	t.Helper()
	a, p, c := storyFixture(t, 3)
	person, err := a.SaveCharacter(p, StoryEntry{Name: "顾", From: c[0], Read: c[0]})
	must(t, err)
	for i, name := range []string{"甲门", "乙门"} {
		sect, err := a.SaveWorldEntry(p, StoryEntry{Kind: "宗门", Name: name, From: c[0], Read: c[0]})
		must(t, err)
		r := StoryEntry{Left: person.ID, Right: sect.ID, Name: "归属", Layer: "势力", Read: c[0], From: c[0], To: c[1]}
		if i == 1 {
			r.From = c[2]
			r.To = ""
		}
		_, err = a.SaveRelation(p, r)
		must(t, err)
	}
	return a, p, c
}
func TestMoveMergeTiming(t *testing.T) {
	for _, later := range []string{"来源", "目标", "合并版本"} {
		t.Run(later, func(t *testing.T) {
			a, p, c := storyFixture(t, 4)
			left, right := c[0], c[0]
			if later == "来源" {
				left = c[1]
			}
			if later == "目标" {
				right = c[1]
			}
			src, e := a.SaveCharacter(p, StoryEntry{Name: "夜行者", From: left})
			must(t, e)
			dst, e := a.SaveCharacter(p, StoryEntry{Name: "渡客", From: right})
			must(t, e)
			m, e := a.PreviewMerge(p, c[2], src.ID, dst.ID)
			must(t, e)
			must(t, a.MergeCharacters(p, c[2], src.ID, dst.ID, "夜行者", "密令", m.Token))
			move := c[2]
			if later == "合并版本" {
				next, e := a.GetCharacter(p, c[3], "作者", dst.ID)
				must(t, e)
				next.From, next.Detail = c[3], "新密令"
				_, e = a.SaveCharacter(p, next)
				must(t, e)
				move = c[3]
			}
			if _, e = a.MoveSection(p, move, -1); e == nil || !strings.Contains(e.Error(), "合并") {
				t.Error("未拦截错误的合并时间", e)
			}
			sections, e := a.ListSections(p)
			must(t, e)
			if sections[2].ID != c[2] {
				t.Error("目录没有回滚")
			}
			u, e := a.PreviewUndoMerge(p, dst.ID)
			must(t, e)
			must(t, a.UndoMerge(p, dst.ID, u.Token))
			_, e = a.MoveSection(p, move, -1)
			must(t, e)
		})
	}
}

func TestMergeEnd(t *testing.T) {
	for _, tc := range []string{"来源", "目标", "后续版本"} {
		t.Run(tc, func(t *testing.T) {
			a, p, c := storyFixture(t, 4)
			left, right := StoryEntry{Name: "甲", From: c[0]}, StoryEntry{Name: "乙", From: c[0]}
			pos := 1
			if tc == "后续版本" {
				pos = 2
			}
			if tc == "目标" {
				right.To = c[pos+1]
			} else {
				left.To = c[pos+1]
			}
			src, e := a.SaveCharacter(p, left)
			must(t, e)
			dst, e := a.SaveCharacter(p, right)
			must(t, e)
			m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
			must(t, e)
			must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "甲", "密令", m.Token))
			if pos == 2 {
				next, e := a.GetCharacter(p, c[1], "作者", dst.ID)
				must(t, e)
				next.From, next.Detail = c[2], "新密令"
				_, e = a.SaveCharacter(p, next)
				must(t, e)
			}
			if _, e = a.MoveSection(p, c[pos], 1); e == nil || !strings.Contains(e.Error(), "合并") {
				t.Errorf("允许越过结束章 %v", e)
			}
			sections, e := a.ListSections(p)
			must(t, e)
			if sections[pos].ID != c[pos] {
				t.Error("未回滚目录")
			}
			u, e := a.PreviewUndoMerge(p, dst.ID)
			must(t, e)
			must(t, a.UndoMerge(p, dst.ID, u.Token))
			_, e = a.MoveSection(p, c[pos], 1)
			must(t, e)
		})
	}
}

func TestMergeLatestInterval(t *testing.T) {
	a, p, c := storyFixture(t, 4)
	src, e := a.SaveCharacter(p, StoryEntry{Name: "甲", From: c[0]})
	must(t, e)
	dst, e := a.SaveCharacter(p, StoryEntry{Name: "乙", From: c[0]})
	must(t, e)
	src.From, src.To = c[1], c[2]
	src, e = a.SaveCharacter(p, src)
	must(t, e)
	m, e := a.PreviewMerge(p, c[2], src.ID, dst.ID)
	must(t, e)
	must(t, a.MergeCharacters(p, c[2], src.ID, dst.ID, "甲", "密令", m.Token))
	src.To = c[1]
	if _, e = a.SaveCharacter(p, src); e == nil {
		t.Error("允许把最新档案结束章改到合并之前")
	}
	merged, e := a.GetCharacter(p, c[2], "作者", dst.ID)
	must(t, e)
	if merged.Alias != "甲" {
		t.Error("结束章应包含在有效期内")
	}
	merged.From = c[3]
	if _, e = a.SaveCharacter(p, merged); e == nil {
		t.Error("过期档案仍可写入合并版本")
	}
	independent, e := a.GetCharacter(p, c[3], "作者", dst.ID)
	must(t, e)
	independent.From, independent.Detail = c[3], "独自渡江"
	_, e = a.SaveCharacter(p, independent)
	must(t, e)
	last, e := a.GetCharacter(p, c[3], "作者", dst.ID)
	must(t, e)
	if last.Alias != "" || last.Detail != "独自渡江" {
		t.Fatal(last)
	}
}

func TestStorySequence(t *testing.T) {
	for seed := uint64(1); seed <= 6; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(seed, 19))
			a, p, order := storyFixture(t, 6)
			src, e := a.SaveCharacter(p, StoryEntry{Name: "甲", From: order[0], To: order[4], Read: order[4]})
			must(t, e)
			dst, e := a.SaveCharacter(p, StoryEntry{Name: "乙", From: order[0], Read: order[0]})
			must(t, e)
			start := ""
			drafts := map[string]Chapter{}
			clue, e := a.SaveClue(p, StoryEntry{Name: "旧信", From: order[1], Due: order[3]})
			must(t, e)
			sect, e := a.SaveWorldEntry(p, StoryEntry{Name: "山门", Kind: "宗门", From: order[0]})
			must(t, e)
			_, e = a.SaveRelation(p, StoryEntry{Left: dst.ID, Right: sect.ID, From: order[0], Name: "归属"})
			must(t, e)
			plan := ""
			actions := []string{"调序", "调序", "调序", "合并或撤销", "合并或撤销", "改稿", "改稿", "规划", "势力", "伏笔", "普通备份", "扩展备份"}
			for round := range 4 {
				for step, index := range rng.Perm(len(actions)) {
					action := actions[index]
					t.Logf("第 %d 步 %s", round*len(actions)+step+1, action)
					switch action {
					case "调序":
						i := 1 + rng.IntN(len(order)-2)
						_, e = a.MoveSection(p, order[i], 1)
						if order[i] == start && order[i+1] == src.To || order[i] == clue.From && order[i+1] == clue.Due {
							if e == nil {
								t.Fatal("越界调序未回滚")
							}
						} else {
							must(t, e)
							order[i], order[i+1] = order[i+1], order[i]
						}
					case "合并或撤销":
						if start == "" {
							start = order[rng.IntN(slices.Index(order, src.To)+1)]
							m, err := a.PreviewMerge(p, start, src.ID, dst.ID)
							must(t, err)
							must(t, a.MergeCharacters(p, start, src.ID, dst.ID, "甲", "密令", m.Token))
						} else {
							u, err := a.PreviewUndoMerge(p, dst.ID)
							must(t, err)
							must(t, a.UndoMerge(p, dst.ID, u.Token))
							start = ""
						}
					case "规划":
						plan = fmt.Sprintf("总纲 %d", round)
						must(t, a.SavePlan(p, "总纲", plan))
					case "势力":
						sect.Name = fmt.Sprintf("山门%d", round)
						_, e = a.SaveWorldEntry(p, sect)
						must(t, e)
					case "伏笔":
						first := slices.Index(order, clue.From)
						clue.Due = order[first+rng.IntN(len(order)-first)]
						_, e = a.SaveClue(p, clue)
						must(t, e)
					case "改稿":
						id := order[rng.IntN(len(order))]
						base, op := drafts[id].Version, newID()
						draft, e := a.SaveDraft(p, id, base, []Block{{"p", "中间稿"}}, newID())
						must(t, e)
						if draft.Version != base+1 {
							t.Fatal("连续改稿版本异常")
						}
						base++
						blocks := []Block{{"p", fmt.Sprintf("第%d轮第%d步", round, step)}}
						for range 2 {
							got, err := a.SaveDraft(p, id, base, blocks, op)
							must(t, err)
							if got.Version != base+1 || !slices.Equal(got.Blocks, blocks) {
								t.Fatal("保存或重试结果异常", got)
							}
						}
						drafts[id] = Chapter{Version: base + 1, Blocks: blocks}
					default:
						var data []byte
						if action == "普通备份" {
							data, e = a.archive(p)
						} else {
							data, _, e = a.extendedArchive(p)
						}
						must(t, e)
						book, err := a.restore(data)
						must(t, err)
						if book.ID == p {
							t.Fatal("恢复覆盖了原作品")
						}
						p = book.ID
					}
					list, err := a.ListSections(p)
					must(t, err)
					plans, err := a.ListPlans(p)
					must(t, err)
					if plans["总纲"] != plan {
						t.Fatal("总纲不一致")
					}
					if len(list) != len(order) {
						t.Fatal("目录长度改变")
					}
					end := slices.Index(order, src.To)
					for i, id := range order {
						got, err := a.readChapter(p, id)
						must(t, err)
						want := drafts[id]
						if list[i].ID != id || got.Version != want.Version || want.Version > 0 && !slices.Equal(got.Blocks, want.Blocks) {
							t.Fatalf("第 %d 章目录或正文异常", i+1)
						}
						for _, who := range []string{"作者", "读者"} {
							visible := i <= end && (who == "作者" || i == end)
							merged := visible && start != "" && i >= slices.Index(order, start)
							g, err := a.QueryGraph(p, id, who, GraphFilter{})
							must(t, err)
							if who == "作者" {
								group, err := storyFind(g.Nodes, sect.ID)
								must(t, err)
								if group.Name != sect.Name || len(g.Edges) != 1 || g.Edges[0].Right != sect.ID {
									t.Fatal("势力或关系丢失")
								}
								if i >= slices.Index(order, clue.From) {
									item, err := storyFind(g.Nodes, clue.ID)
									must(t, err)
									if item.Due != clue.Due {
										t.Fatal("伏笔期限变化")
									}
								}
							}
							target, err := storyFind(g.Nodes, dst.ID)
							must(t, err)
							_, absent := storyFind(g.Nodes, src.ID)
							if (absent == nil) != (visible && !merged) || (target.Alias == "甲") != merged || (target.Detail == "密令") != merged {
								t.Fatalf("第 %d 章%s图谱异常 %+v", i+1, who, g.Nodes)
							}
						}
					}
				}
			}
		})
	}
}

func TestMoveAffiliation(t *testing.T) {
	a, p, c := affiliationFixture(t)
	_, err := a.MoveSection(p, c[2], -1)
	if err == nil || !strings.Contains(err.Error(), "归属") {
		t.Errorf("漏检调序冲突 %v", err)
	}
	sections, err := a.ListSections(p)
	must(t, err)
	if sections[1].ID != c[1] {
		t.Error("调序失败未回滚")
	}
	req, err := a.prompt(AIRequest{ProjectID: p, ChapterID: c[2], Observer: "读者", Task: "构思", Text: "下一幕", Limit: 1024}, Provider{})
	must(t, err)
	if strings.Count(req, "归属") != 1 || !strings.Contains(req, "顾 归属 乙门") {
		t.Error(req)
	}
}

func TestMoveRelationBounds(t *testing.T) {
	a, p, c := affiliationFixture(t)
	t.Run("宗门延长与反向重复", func(t *testing.T) {
		a, p, c := storyFixture(t, 3)
		person, err := a.SaveCharacter(p, StoryEntry{Name: "顾", From: c[0]})
		must(t, err)
		first, err := a.SaveWorldEntry(p, StoryEntry{Kind: "宗门", Name: "甲门", From: c[0], To: c[1]})
		must(t, err)
		second, err := a.SaveWorldEntry(p, StoryEntry{Kind: "宗门", Name: "乙门", From: c[0]})
		must(t, err)
		_, err = a.SaveRelation(p, StoryEntry{Left: person.ID, Right: first.ID, Name: "归属", From: c[0]})
		must(t, err)
		_, err = a.SaveRelation(p, StoryEntry{Left: person.ID, Right: second.ID, Name: "归属", From: c[2]})
		must(t, err)
		first.To = c[2]
		if _, err = a.SaveWorldEntry(p, first); err == nil {
			t.Fatal("延长宗门有效期造成双重归属")
		}
		_, err = a.SaveRelation(p, StoryEntry{Left: first.ID, Right: second.ID, Name: "结盟", From: c[0]})
		must(t, err)
		if _, err = a.SaveRelation(p, StoryEntry{Left: second.ID, Right: first.ID, Name: "结盟", From: c[1], Both: true}); err == nil {
			t.Fatal("双向关系重复覆盖已有单向关系")
		}
	})
	if _, err := a.MoveSection(p, c[1], -1); err == nil {
		t.Error("允许关系结束章排在生效章之前")
	}
	for _, kind := range []string{"人物", "宗门", "技能", "地点"} {
		t.Run(kind, func(t *testing.T) {
			a, p, c := storyFixture(t, 4)
			left, err := a.SaveCharacter(p, StoryEntry{Name: "林", From: c[0]})
			must(t, err)
			save := a.SaveWorldEntry
			r := StoryEntry{From: c[2], Name: "归属"}
			if kind == "人物" {
				save = a.SaveCharacter
				r.Name = "师徒"
			}
			if kind == "技能" {
				r.Name = "习得"
			}
			if kind == "地点" {
				left, err = a.SaveWorldEntry(p, StoryEntry{Name: "山门", Kind: "地点", From: c[0]})
				must(t, err)
				r.Name = "步行"
			}
			right, err := save(p, StoryEntry{Name: "乙", Kind: kind, From: c[0]})
			must(t, err)
			right.From, right.To = c[1], c[3]
			right, err = save(p, right)
			must(t, err)
			r.Left, r.Right = left.ID, right.ID
			if kind == "地点" {
				_, err = a.SaveRoute(p, r)
			} else {
				_, err = a.SaveRelation(p, r)
			}
			must(t, err)
			if _, err = a.MoveSection(p, c[2], 1); err == nil {
				t.Error("关系越过端点结束章")
			}
			right.To = c[1]
			if _, err = save(p, right); err == nil {
				t.Error("缩短端点有效期使关系失效")
			}
			right.To = c[2]
			_, err = save(p, right)
			must(t, err)
			g, err := a.QueryGraph(p, c[2], "作者", GraphFilter{})
			must(t, err)
			if len(g.Edges) != 1 {
				t.Fatal("结束章应保留关系")
			}
			if kind == "人物" {
				// 模拟旧版已经存下关系晚于一方退场的作品。
				db, err := a.project(p)
				must(t, err)
				_, err = db.Exec("UPDATE story_entries SET body=json_set(body,'$.to',?) WHERE id=?", c[1], left.ID)
				must(t, err)
				_, err = db.Exec("UPDATE story_entries SET body=json_set(body,'$.to',?) WHERE id=? AND chapter=?", c[1], right.ID, c[1])
				must(t, err)
				if _, err = a.archive(p); err == nil {
					t.Fatal("普通备份放行过期关系")
				}
				b, _, err := a.extendedArchive(p)
				must(t, err)
				if _, err = verifyRestore(b); err == nil {
					t.Fatal("扩展试恢复放行过期关系")
				}
				if _, err = a.restore(b); err == nil {
					t.Fatal("正式恢复放行过期关系")
				}
				_, err = save(p, right)
				must(t, err)
				if _, err = a.archive(p); err == nil {
					t.Fatal("尚有一方过期却能通过备份校验")
				}
				_, err = a.SaveCharacter(p, left)
				must(t, err)
				_, err = a.archive(p)
				must(t, err)
			}
		})
	}
}

func TestMoveBeforeCharacter(t *testing.T) {
	a, p, c := storyFixture(t, 2)
	src, err := a.SaveCharacter(p, StoryEntry{Name: "甲", From: c[0]})
	must(t, err)
	dst, err := a.SaveCharacter(p, StoryEntry{Name: "乙", From: c[0]})
	must(t, err)
	_, err = a.SaveRelation(p, StoryEntry{Left: src.ID, Right: dst.ID, Name: "结义", From: c[1]})
	must(t, err)
	if _, err = a.MoveSection(p, c[1], -1); err == nil {
		t.Error("人物未登场就建立关系")
	}
}
func TestReviewOldAffiliations(t *testing.T) {
	a, p, c := affiliationFixture(t)
	db, err := a.project(p)
	must(t, err)
	// 模拟旧版已保存的冲突目录。
	_, err = db.Exec("UPDATE sections SET sort_key=5-sort_key WHERE sort_key IN (2,3)")
	must(t, err)
	issues, err := a.ReviewMemory(p, c[2], "作者")
	must(t, err)
	if len(issues) != 1 || issues[0].Entry == "" || len(issues[0].Related) != 1 || !strings.Contains(issues[0].Reason, "甲门") || !strings.Contains(issues[0].Reason, "乙门") {
		t.Errorf("未提供两条冲突关系 %v", issues)
	}
	_, err = a.prompt(AIRequest{ProjectID: p, ChapterID: c[2], Observer: "读者", Task: "构思", Text: "下一幕", Limit: 1024}, Provider{})
	if err == nil {
		t.Error("旧库冲突进入请求")
	}
	_, err = a.MoveSection(p, c[2], 1)
	must(t, err)
	issues, err = a.ReviewMemory(p, c[2], "作者")
	must(t, err)
	if len(issues) != 0 {
		t.Errorf("修正顺序后仍报冲突 %v", issues)
	}
}

func TestMergeRequiresConfirmation(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	from, err := a.SaveCharacter(p, StoryEntry{Name: "砚", From: c[0]})
	must(t, err)
	into, err := a.SaveCharacter(p, StoryEntry{Name: "沈砚", From: c[0]})
	must(t, err)
	if err = a.MergeCharacters(p, c[0], from.ID, into.ID, "砚", "行者", ""); err == nil {
		t.Fatal("未确认即合并人物")
	}
	m, err := a.PreviewMerge(p, c[0], from.ID, into.ID)
	must(t, err)
	_, err = a.SaveEvent(p, StoryEntry{Name: "初遇", From: c[0], People: []string{from.ID}})
	must(t, err)
	if err = a.MergeCharacters(p, c[0], from.ID, into.ID, "砚", "行者", m.Token); err == nil {
		t.Fatal("旧预览仍可合并")
	}
	m, err = a.PreviewMerge(p, c[0], from.ID, into.ID)
	must(t, err)
	must(t, a.MergeCharacters(p, c[0], from.ID, into.ID, "砚", "行者", m.Token))
	if err = a.UndoMerge(p, into.ID, m.Token); err == nil {
		t.Fatal("合并凭据用于撤销")
	}
	undo, err := a.PreviewUndoMerge(p, into.ID)
	must(t, err)
	must(t, a.UndoMerge(p, into.ID, undo.Token))
	if err = a.UndoMerge(p, into.ID, undo.Token); err == nil {
		t.Fatal("允许重复撤销")
	}
}

func TestStoryFactRequiresEvidence(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	if _, err := a.SaveFact(p, StoryEntry{Name: "无依据", From: c[0]}); err == nil {
		t.Fatal("无依据的推测被写为事实")
	}
}

func TestStoryRefinalizeRejectsPreviousFact(t *testing.T) {
	a, p, c := storyFixture(t, 3)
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
	facts, err := a.FindFacts(p, c[0], "作者", "错误判断")
	must(t, err)
	if len(facts) != 1 {
		t.Fatal(facts)
	}
	later := facts[0]
	later.From, later.Detail = c[1], "后章补充说明"
	_, err = a.SaveFact(p, later)
	must(t, err)
	req.Operation, req.Version, req.Facts = newID(), ch.Version, nil
	if _, err = a.FinalizeChapter(p, req); err != nil {
		t.Fatal(err)
	}
	got, err := a.storyContext(p, c[0], "作者")
	if err != nil || strings.Contains(got, "错误判断") {
		t.Fatal(got, err)
	}
	facts, err = a.FindFacts(p, c[2], "作者", "错误判断")
	must(t, err)
	if len(facts) != 0 {
		t.Error("旧事实的后章版本仍能检索")
	}
	// 模拟旧版留下的后章记录，未标记过期但引用的定稿已被替换。
	db, err := a.project(p)
	must(t, err)
	_, err = db.Exec("UPDATE story_entries SET stale=0 WHERE id=? AND chapter=?", later.ID, c[1])
	must(t, err)
	prompt, err := a.prompt(AIRequest{ProjectID: p, ChapterID: c[2], Observer: "作者", Task: "构思", Text: "判断", Limit: 128}, Provider{})
	must(t, err)
	if strings.Contains(prompt, "错误判断") {
		t.Error("旧事实进入构思请求", prompt)
	}
	if _, err = a.SaveFact(p, later); err == nil {
		t.Error("旧窗口重新启用了已撤销事实")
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
	final := memoryFinal(t, a, p, c[1], "沈砚进山。")
	must(t, a.SaveSummary(p, StorySummary{Chapter: c[1], Revision: final.RevisionID, Observer: "读者", Text: "沈砚已经习得听火诀。"}))
	e.From = c[2]
	if _, err = a.SaveRelation(p, e); err != nil {
		t.Fatal(err)
	}
	s, err := a.GetSummary(p, c[1], "读者")
	must(t, err)
	if !s.Stale || s.Text != "" {
		t.Fatal("提前习得的旧摘要仍生效", s)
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

func TestStoryItinerary(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	var stops []string
	for _, name := range []string{"北门", "木桥", "潮汐台"} {
		place, err := a.SaveWorldEntry(p, StoryEntry{Name: name, Kind: "地点", From: c[0]})
		if err != nil {
			t.Fatal(err)
		}
		stops = append(stops, place.ID)
	}
	for i, d := range []int{25, 30} {
		if _, err := a.SaveRoute(p, StoryEntry{Name: "步行", Left: stops[i], Right: stops[i+1], Minutes: d, From: c[0], Both: true}); err != nil {
			t.Fatal(err)
		}
	}
	ch, err := a.readChapter(p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text      string
		conflicts int
	}{
		{"他步行从北门经木桥到潮汐台，全程只用了三十分钟。", 1},
		{"他步行从北门经木桥到潮汐台，全程一小时。", 0},
		{"他步行从北门经木桥到潮汐台，一个半小时往返。", 1},
		{"他步行从北门经木桥到潮汐台，一小时五十分钟往返。", 0},
		{"他骑马从北门经木桥到潮汐台，全程十分钟。", 0},
		{"他步行从北门到木桥半小时，又等了五分钟。", 0},
	} {
		ch.Blocks[0].Text = tc.text
		ch, err = a.SaveDraft(p, c[0], ch.Version, ch.Blocks, newID())
		if err != nil {
			t.Fatal(err)
		}
		issues, err := a.ReviewMemory(p, c[0], "作者")
		if err != nil || len(issues) != tc.conflicts {
			t.Fatalf("%s %v %v", tc.text, issues, err)
		}
		if tc.conflicts == 1 && (!strings.Contains(issues[0].Reason, "木桥") || issues[0].Block != ch.Blocks[0].ID) {
			t.Fatal(issues)
		}
	}
}

func TestStoryWeather(t *testing.T) {
	a, p, c := storyFixture(t, 1)
	rain, err := a.SaveWorldEntry(p, StoryEntry{Name: "凝潮术", Kind: "技能", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	fire, err := a.SaveWorldEntry(p, StoryEntry{Name: "听火诀", Kind: "技能", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.SaveRelation(p, StoryEntry{Name: "克制", Layer: "技能克制", Detail: "仅在雨中生效", Left: rain.ID, Right: fire.ID, From: c[0], Except: "灵符"})
	if err != nil {
		t.Fatal(err)
	}
	ch, err := a.readChapter(p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ text, want string }{
		{"凝潮术压制了听火诀。", "天气未知"},
		{"晴空万里，凝潮术压制了听火诀。", "晴"},
		{"大雨倾盆，凝潮术压制了听火诀。", ""},
		{"大雨倾盆，听火诀压制了凝潮术。", "方向"},
		{"晴空万里，靠灵符使凝潮术压制了听火诀。", ""},
		{"凝潮术与听火诀各有长处。", ""},
	} {
		ch.Blocks[0].Text = tc.text
		ch, err = a.SaveDraft(p, c[0], ch.Version, ch.Blocks, newID())
		if err != nil {
			t.Fatal(err)
		}
		issues, err := a.ReviewMemory(p, c[0], "作者")
		if err != nil || tc.want == "" && len(issues) != 0 || tc.want != "" && (len(issues) != 1 || issues[0].Entry != r.ID || !strings.Contains(issues[0].Reason, tc.want)) {
			t.Fatalf("%s %v %v", tc.text, issues, err)
		}
	}
}

func TestStoryTravelModes(t *testing.T) {
	names := map[string]string{"n": "北门", "q": "木桥", "t": "潮汐台"}
	routes := []StoryEntry{{ID: "walk", Left: "n", Right: "q", Name: "步行", Minutes: 20}, {ID: "boat", Left: "q", Right: "t", Name: "乘船", Minutes: 35}}
	issue, found := reviewJourney("步行从北门到木桥，再乘船去潮汐台，全程半小时", names, routes)
	if !found || len(issue.Related) != 1 || issue.Related[0] != "boat" || !strings.Contains(issue.Reason, "55 分钟") {
		t.Fatal(issue)
	}
	routes[1].Minutes = 0
	if issue, found = reviewJourney("步行从北门到木桥，再乘船去潮汐台，全程半小时", names, routes); found {
		t.Fatal("未知航程不能推算", issue)
	}
}

func TestStoryOfflineSummary(t *testing.T) {
	a, p, c := storyFixture(t, 2)
	blocks := []Block{{newID(), "开头。" + strings.Repeat("很久以前。", 150)}, {newID(), "中途发现了线索。"}, {newID(), "凶手逃走了。"}}
	ch, err := a.SaveDraft(p, c[0], 0, blocks, newID())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.FinalizeChapter(p, StoryFinal{Chapter: c[0], Version: ch.Version, Operation: newID()}); err != nil {
		t.Fatal(err)
	}
	s, err := a.GetSummary(p, c[0], "作者")
	if err != nil || !strings.Contains(s.Text, "开头") || !strings.Contains(s.Text, "线索") || !strings.Contains(s.Text, "逃走") {
		t.Fatal(s, err)
	}
	current, err := a.priorStoryContext(p, c[0], "作者")
	if err != nil || current != "" {
		t.Fatal("生成摘要时重复了本章摘要", current, err)
	}
	next, err := a.priorStoryContext(p, c[1], "作者")
	if err != nil || !strings.Contains(next, "逃走") {
		t.Fatal(next, err)
	}
}

func TestStoryModelCandidate(t *testing.T) {
	a, p, c := storyFixture(t, 2)
	ch, err := a.SaveDraft(p, c[0], 0, []Block{{newID(), "他回到了故乡。"}}, newID())
	if err != nil {
		t.Fatal(err)
	}
	ch, err = a.FinalizeChapter(p, StoryFinal{Chapter: c[0], Version: ch.Version, Operation: newID()})
	if err != nil {
		t.Fatal(err)
	}
	db, err := a.runDB(p)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := a.SaveProvider(Provider{Channel: "local", URL: "http://127.0.0.1:18521/v1", Model: "heartpen-qwen", Enabled: true, Currency: "CNY"}, "")
	must(t, err)
	must(t, a.SavePlan(p, "总纲", "未来剧情"))
	candidate := func(task, text string) AIRun {
		v, err := a.PreviewContext(AIRequest{ProjectID: p, ChapterID: c[0], Version: ch.Version, Observer: "作者", Task: task, Limit: 200, ProviderID: provider.ID})
		must(t, err)
		if strings.Contains(v.Prompt, "未来剧情") {
			t.Fatal("记忆任务夹带规划")
		}
		return AIRun{ID: newID(), Status: "completed", Text: text, Request: v.Request, Scope: v.scope}
	}
	run := candidate("前情摘要", "他重返故乡。")
	insert := func(r AIRun) {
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
	obsolete.ID, obsolete.Scope = newID(), "旧上下文"
	insert(obsolete)
	review := candidate("一致性检查", "动机待核实。第1段「他回到了故乡」；第1段「捏造的话」；第9段「他回到了故乡」。")
	insert(review)
	notes, err := a.StoryCandidates(p, c[0], "作者", "一致性检查")
	if err != nil || len(notes) != 1 || len(notes[0].Evidence) != 1 || notes[0].Evidence[0].Block != ch.Blocks[0].ID || notes[0].Evidence[0].Text != "他回到了故乡" {
		t.Fatal("模型引文未与原文对照", notes, err)
	}
	wrong := run
	wrong.ID = newID()
	wrong.Request.ChapterID = c[1]
	insert(wrong)
	wrong = run
	wrong.ID = newID()
	wrong.Request.Observer = "读者"
	insert(wrong)
	wrong = run
	wrong.ID = newID()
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
	must(t, err)
	if saved.Text != run.Text {
		t.Fatal("采纳的摘要未保存")
	}
	_, err = a.SaveCharacter(p, StoryEntry{Name: "后来者", From: c[0]})
	must(t, err)
	if err = a.SaveSummary(p, old); err == nil {
		t.Fatal("设定变化后仍能采纳原候选")
	}
	ch, err = a.SaveDraft(p, c[0], ch.Version, ch.Blocks, newID())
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
