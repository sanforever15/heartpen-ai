package people_test

import (
	"strings"
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/models"
	"heartpen-ai/pages/shared"
)

func TestMergeFutureLinks(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 5)
	person := func(name, end string) string {
		x, err := a.SaveCharacter(p, store.StoryEntry{Name: name, From: c[0], To: end})
		testutil.Must(t, err)
		return x.ID
	}
	src, dst, peer := person("渡客", ""), person("萧陌", c[3]), person("船夫", "")
	_, err := a.SaveRelation(p, store.StoryEntry{Name: "旧友", From: c[0], Left: person("旧客", c[0]), Right: src})
	testutil.Must(t, err)
	_, err = a.SaveEvent(p, store.StoryEntry{Name: "启程", From: c[0], To: c[0], People: []string{src}})
	testutil.Must(t, err)
	_, err = a.SaveEvent(p, store.StoryEntry{Name: "归来", From: c[4], People: []string{src}})
	testutil.Must(t, err)
	r, err := a.SaveRelation(p, store.StoryEntry{Name: "师徒", From: c[2], Left: src, Right: peer})
	testutil.Must(t, err)
	r.From = c[3]
	r.Detail = "传授心法"
	_, err = a.SaveRelation(p, r)
	testutil.Must(t, err)
	_, err = a.SaveEvent(p, store.StoryEntry{Name: "过桥", From: c[3], People: []string{src}})
	testutil.Must(t, err)
	m, err := a.PreviewMerge(p, c[1], src, dst)
	testutil.Must(t, err)
	if m.Links != 2 {
		t.Fatalf("应计入关系和事件各一条，实际为 %d", m.Links)
	}
	testutil.Must(t, a.MergeCharacters(p, c[1], src, dst, "", "", m.Token))
	got, err := a.GetRelation(p, c[3], "作者", r.ID)
	testutil.Must(t, err)
	if got.Left != dst {
		t.Fatal("第四章关系未转移")
	}
}

func TestMergeDisclosure(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 4)
	src, e := a.SaveCharacter(p, store.StoryEntry{Name: "渡客", From: c[0], Read: c[0]})
	testutil.Must(t, e)
	dst, e := a.SaveCharacter(p, store.StoryEntry{Name: "萧陌", From: c[0], Read: c[0]})
	testutil.Must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "渡客", "行者", m.Token))
	changed, e := a.GetCharacter(p, c[1], "作者", dst.ID)
	testutil.Must(t, e)
	changed.Read = c[3]
	_, e = a.SaveCharacter(p, changed)
	testutil.Must(t, e)
	for i := range c {
		got, e := ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: c[i], Version: 0, Observer: "读者", Task: "构思", Text: "下一场怎么写", Limit: 1024}, models.Provider{})
		testutil.Must(t, e)
		if strings.Contains(got, "萧陌") != (i == 0 || i == 3) {
			t.Errorf("第%d章请求=%s", i+1, got)
		}
	}
	u, e := a.PreviewUndoMerge(p, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.UndoMerge(p, dst.ID, u.Token))
	after, e := a.GetCharacter(p, c[2], "作者", dst.ID)
	testutil.Must(t, e)
	if after.Alias != "" || after.Detail != "" || after.Read != c[3] {
		t.Fatal("撤销合并后应保留新的披露时间，并移除合并别名", after)
	}
}

func TestMergeHiddenAlias(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 3)
	observer, e := a.SaveCharacter(p, store.StoryEntry{Name: "船夫", From: c[0]})
	testutil.Must(t, e)
	src, e := a.SaveCharacter(p, store.StoryEntry{Name: "夜行者", From: c[0], Read: c[2], Known: map[string]string{observer.ID: c[2]}})
	testutil.Must(t, e)
	dst, e := a.SaveCharacter(p, store.StoryEntry{Name: "渡客", From: c[0], Read: c[0], Known: map[string]string{observer.ID: c[0]}})
	testutil.Must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "夜行者", "密令", m.Token))
	for _, who := range []string{"作者", "读者", observer.ID} {
		for i, id := range c {
			prompt, e := ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: id, Observer: who, Task: "构思", Text: "下一场", Limit: 1024}, models.Provider{})
			testutil.Must(t, e)
			want := i == 2 || who == "作者" && i == 1
			if strings.Contains(prompt, "密令") != want || who != "作者" && i < 2 && strings.Contains(prompt, "夜行者") {
				t.Errorf("%s 第 %d 章错误披露 %s", who, i+1, prompt)
			}
		}
	}
}

func TestMergeBackdate(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 4)
	src, e := a.SaveCharacter(p, store.StoryEntry{Name: "夜行者", From: c[0], Read: c[3]})
	testutil.Must(t, e)
	dst, e := a.SaveCharacter(p, store.StoryEntry{Name: "渡客", From: c[0], Read: c[0], Detail: "白衣"})
	testutil.Must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "夜行者", "密令", m.Token))
	edited, e := a.GetCharacter(p, c[2], "作者", dst.ID)
	testutil.Must(t, e)
	edited.From = c[0]
	edited.Name = "渡客乙"
	if _, e = a.SaveCharacter(p, edited); e == nil {
		t.Error("允许将合并档案写回合并前")
	}
	u, e := a.PreviewUndoMerge(p, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.UndoMerge(p, dst.ID, u.Token))
	got, e := ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: c[0], Observer: "读者", Task: "构思", Text: "继续", Limit: 1024}, models.Provider{})
	testutil.Must(t, e)
	if strings.Contains(got, "夜行者") || strings.Contains(got, "密令") {
		t.Errorf("撤销后读者请求含合并信息 %s", got)
	}
}

func TestMergeLaterVersion(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 4)
	person, e := a.SaveCharacter(p, store.StoryEntry{Name: "船夫", From: c[0]})
	testutil.Must(t, e)
	src, e := a.SaveCharacter(p, store.StoryEntry{Name: "夜行者", From: c[0], Read: c[3], Known: map[string]string{person.ID: c[3]}})
	testutil.Must(t, e)
	dst, e := a.SaveCharacter(p, store.StoryEntry{Name: "渡客", Alias: "旅人", Detail: "白衣", From: c[0], Read: c[0], Known: map[string]string{person.ID: c[0]}})
	testutil.Must(t, e)
	m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "夜行者", "密令", m.Token))
	changed, e := a.GetCharacter(p, c[2], "作者", dst.ID)
	testutil.Must(t, e)
	changed.From, changed.Name = c[2], "渡客乙"
	_, e = a.SaveCharacter(p, changed)
	testutil.Must(t, e)
	check := func(book string) {
		t.Helper()
		for _, who := range []string{"读者", person.ID} {
			got, e := ai.Prompt(a.AI, models.AIRequest{ProjectID: book, ChapterID: c[2], Observer: who, Task: "构思", Text: "下一场怎么写", Limit: 1024}, models.Provider{})
			testutil.Must(t, e)
			if strings.Contains(got, "夜行者") || strings.Contains(got, "密令") || !strings.Contains(got, "渡客乙") {
				t.Errorf("受限视角包含错误信息 %s", got)
			}
		}
	}
	check(p)
	changed.Detail = "新密令"
	_, e = a.SaveCharacter(p, changed)
	testutil.Must(t, e)
	backup, e := shared.BuildArchive(a.Shared, p)
	testutil.Must(t, e)
	copy, e := shared.Restore(a.Shared, backup)
	testutil.Must(t, e)
	check(copy.ID)
	earlier, e := a.GetCharacter(copy.ID, c[1], "作者", dst.ID)
	testutil.Must(t, e)
	later, e := a.GetCharacter(copy.ID, c[3], "读者", dst.ID)
	testutil.Must(t, e)
	if earlier.Detail != "密令" || later.Detail != "新密令" || later.Alias != "夜行者" {
		t.Fatal(earlier, later)
	}
	u, e := a.PreviewUndoMerge(copy.ID, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.UndoMerge(copy.ID, dst.ID, u.Token))
	check(copy.ID)
	after, e := a.GetCharacter(copy.ID, c[2], "作者", dst.ID)
	testutil.Must(t, e)
	if after.Alias != "旅人" || after.Detail != "白衣" || after.Name != "渡客乙" {
		t.Fatal("撤销后人物档案错误", after)
	}
}

func TestMergeEditLinks(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 4)
	src, err := a.SaveCharacter(p, store.StoryEntry{Name: "甲", From: c[0], Read: c[3], To: c[2]})
	testutil.Must(t, err)
	dst, err := a.SaveCharacter(p, store.StoryEntry{Name: "乙", From: c[0], Read: c[0]})
	testutil.Must(t, err)
	sect, err := a.SaveWorldEntry(p, store.StoryEntry{Kind: "宗门", Name: "星海", From: c[0], Read: c[0]})
	testutil.Must(t, err)
	r, err := a.SaveRelation(p, store.StoryEntry{Left: src.ID, Right: sect.ID, Name: "归属", From: c[0], Read: c[0], Layer: "势力"})
	testutil.Must(t, err)
	_, err = a.SaveEvent(p, store.StoryEntry{Name: "茶会", From: c[0], People: []string{src.ID}})
	testutil.Must(t, err)
	m, err := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	testutil.Must(t, err)
	testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "甲", "", m.Token))
	r, err = a.GetRelation(p, c[2], "作者", r.ID)
	testutil.Must(t, err)
	r.Detail = "受命守山"
	_, err = a.SaveRelation(p, r)
	testutil.Must(t, err)
	events, err := a.ListEvents(p, c[2], "作者")
	testutil.Must(t, err)
	ev := events[0]
	ev.From = c[3]
	if _, err = a.SaveEvent(p, ev); err == nil {
		t.Error("允许把合并事件移至原参与人退场之后")
	}
	_, err = shared.BuildArchive(a.Shared, p)
	testutil.Must(t, err)
	ev.From = c[2]
	ev.Detail = "重逢"
	_, err = a.SaveEvent(p, ev)
	testutil.Must(t, err)
	backup, _, err := shared.ExtendedArchive(a.Shared, p)
	testutil.Must(t, err)
	restored, err := shared.Restore(a.Shared, backup)
	testutil.Must(t, err)
	p = restored.ID
	early, err := a.GetRelation(p, c[0], "作者", r.ID)
	testutil.Must(t, err)
	if early.Left != src.ID {
		t.Error("第1章关系已改为乙，早于第2章合并生效时间")
	}
	req, err := ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: c[0], Observer: "读者", Task: "构思", Text: "下一幕", Limit: 1024}, models.Provider{})
	testutil.Must(t, err)
	if strings.Contains(req, "受命守山") {
		t.Error("第1章读者提示词出现错误归属", req)
	}
	u, err := a.PreviewUndoMerge(p, dst.ID)
	testutil.Must(t, err)
	testutil.Must(t, a.UndoMerge(p, dst.ID, u.Token))
	r.Detail = "旧窗口的关系说明"
	if _, err = a.SaveRelation(p, r); err == nil {
		t.Error("撤销合并后仍可提交旧关系")
	}
	ev.Detail = "旧窗口的事件说明"
	if _, err = a.SaveEvent(p, ev); err == nil {
		t.Error("撤销合并后仍可提交旧事件")
	}
	after, err := a.GetRelation(p, c[2], "作者", r.ID)
	testutil.Must(t, err)
	if after.Left != src.ID || after.Detail != "受命守山" {
		t.Error("撤销后归属仍属于乙")
	}
	events, err = a.ListEvents(p, c[2], "作者")
	testutil.Must(t, err)
	if len(events) != 1 || len(events[0].People) != 1 || events[0].People[0] != src.ID || events[0].Detail != "重逢" {
		t.Error("撤销后事件参与者仍为乙")
	}
}

func TestMergeLaterTarget(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	src, err := a.SaveCharacter(p, store.StoryEntry{Name: "甲", From: c[0]})
	testutil.Must(t, err)
	dst, err := a.SaveCharacter(p, store.StoryEntry{Name: "乙", From: c[1]})
	testutil.Must(t, err)
	other, err := a.SaveCharacter(p, store.StoryEntry{Name: "丙", From: c[0]})
	testutil.Must(t, err)
	r, err := a.SaveRelation(p, store.StoryEntry{Name: "师徒", From: c[0], Left: other.ID, Right: src.ID})
	testutil.Must(t, err)
	_, err = a.SaveEvent(p, store.StoryEntry{Name: "茶会", From: c[1], People: []string{src.ID, dst.ID}})
	testutil.Must(t, err)
	m, err := a.PreviewMerge(p, c[1], src.ID, dst.ID)
	testutil.Must(t, err)
	testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "甲", "", m.Token))
	r, err = a.GetRelation(p, c[1], "作者", r.ID)
	testutil.Must(t, err)
	r.Detail = "传剑"
	_, err = a.SaveRelation(p, r)
	testutil.Must(t, err)
	events, err := a.ListEvents(p, c[1], "作者")
	testutil.Must(t, err)
	if len(events[0].People) != 1 {
		t.Fatal("合并后参与者重复")
	}
	events[0].People = append(events[0].People, other.ID)
	_, err = a.SaveEvent(p, events[0])
	testutil.Must(t, err)
	u, err := a.PreviewUndoMerge(p, dst.ID)
	testutil.Must(t, err)
	testutil.Must(t, a.UndoMerge(p, dst.ID, u.Token))
	r, err = a.GetRelation(p, c[0], "作者", r.ID)
	testutil.Must(t, err)
	events, err = a.ListEvents(p, c[1], "作者")
	testutil.Must(t, err)
	if r.Right != src.ID || r.Detail != "传剑" || len(events[0].People) != 3 {
		t.Fatal(r, events)
	}
}

func TestMergeExistingAffiliations(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	var people []string
	for _, name := range []string{"甲", "乙"} {
		person, err := a.SaveCharacter(p, store.StoryEntry{Name: name, From: c[0]})
		testutil.Must(t, err)
		people = append(people, person.ID)
		sect, err := a.SaveWorldEntry(p, store.StoryEntry{Name: name + "门", Kind: "宗门", From: c[0]})
		testutil.Must(t, err)
		_, err = a.SaveRelation(p, store.StoryEntry{Name: "归属", Left: person.ID, Right: sect.ID, From: c[0], Layer: "势力"})
		testutil.Must(t, err)
	}
	m, err := a.PreviewMerge(p, c[1], people[0], people[1])
	testutil.Must(t, err)
	err = a.MergeCharacters(p, c[1], people[0], people[1], "甲", "", m.Token)
	if err == nil || !strings.Contains(err.Error(), "归属") {
		t.Errorf("未拦截互斥归属 %v", err)
	}
	list, err := a.ListCharacters(p, c[1], "作者")
	testutil.Must(t, err)
	if len(list) != 2 {
		t.Error("合并失败没有回滚")
	}
}

func TestMergeRequiresConfirmation(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	from, err := a.SaveCharacter(p, store.StoryEntry{Name: "砚", From: c[0]})
	testutil.Must(t, err)
	into, err := a.SaveCharacter(p, store.StoryEntry{Name: "沈砚", From: c[0]})
	testutil.Must(t, err)
	if err = a.MergeCharacters(p, c[0], from.ID, into.ID, "砚", "行者", ""); err == nil {
		t.Fatal("未确认即合并人物")
	}
	m, err := a.PreviewMerge(p, c[0], from.ID, into.ID)
	testutil.Must(t, err)
	_, err = a.SaveEvent(p, store.StoryEntry{Name: "初遇", From: c[0], People: []string{from.ID}})
	testutil.Must(t, err)
	if err = a.MergeCharacters(p, c[0], from.ID, into.ID, "砚", "行者", m.Token); err == nil {
		t.Fatal("旧预览仍可合并")
	}
	m, err = a.PreviewMerge(p, c[0], from.ID, into.ID)
	testutil.Must(t, err)
	testutil.Must(t, a.MergeCharacters(p, c[0], from.ID, into.ID, "砚", "行者", m.Token))
	if err = a.UndoMerge(p, into.ID, m.Token); err == nil {
		t.Fatal("合并凭据用于撤销")
	}
	undo, err := a.PreviewUndoMerge(p, into.ID)
	testutil.Must(t, err)
	testutil.Must(t, a.UndoMerge(p, into.ID, undo.Token))
	if err = a.UndoMerge(p, into.ID, undo.Token); err == nil {
		t.Fatal("允许重复撤销")
	}
}
