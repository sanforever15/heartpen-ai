package main

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestUndoAfterEdit(t *testing.T) {
	a, p, ids := storyFixture(t, 1)
	db, e := a.runDB(p)
	must(t, e)
	c, e := a.SaveDraft(p, ids[0], 0, []Block{{"a", "甲"}, {"b", "乙"}, {"c", "丙"}}, newID())
	must(t, e)
	r := AIRun{ID: newID(), Status: "completed", Text: "新甲\n新乙\n新丙", Request: AIRequest{ProjectID: p, ChapterID: c.ID, Version: c.Version, Observer: "作者", Task: "改写", Selection: &AISelection{First: "a", Last: "c", To: 1, Text: "甲\n乙\n丙"}}}
	raw, e := json.Marshal(r)
	must(t, e)
	_, e = db.Exec("INSERT INTO ai_runs(id,data) VALUES(?,?)", r.ID, string(raw))
	must(t, e)
	c, e = a.ApplyChange(p, r.ID, c.Version, []int{0, 2}, newID())
	must(t, e)
	c.Blocks[1].Text = "手改"
	c, e = a.SaveDraft(p, c.ID, c.Version, c.Blocks, newID())
	must(t, e)
	plan, e := a.PreviewUndoChange(p, r.ID)
	must(t, e)
	if plan.Version != c.Version || plan.Conflict != "" || len(plan.Changes) != 2 || plan.Changes[1].Number != 3 || plan.Changes[0].Restore[0].Text != "甲" {
		t.Fatal(plan)
	}
	if _, e = a.UndoChange(p, r.ID, newID()); e == nil {
		t.Fatal("已有手改时旧接口不可跳过确认")
	}
	c.Blocks[2].Text = "手改丙"
	c, e = a.SaveDraft(p, c.ID, c.Version, c.Blocks, newID())
	must(t, e)
	conflict, e := a.PreviewUndoChange(p, r.ID)
	must(t, e)
	if conflict.Conflict == "" {
		t.Fatal("未标出手改冲突")
	}
	if _, e = a.UndoChangeAt(p, r.ID, c.Version, conflict.Snapshot, newID()); e == nil {
		t.Fatal("撤销覆盖冲突")
	}
	c, e = a.ReadChapter(p, c.ID)
	must(t, e)
	if c.Blocks[0].Text != "新甲" || c.Blocks[2].Text != "手改丙" {
		t.Fatal("冲突导致部分撤销")
	}
	c.Blocks[2].Text = "新丙"
	c, e = a.SaveDraft(p, c.ID, c.Version, c.Blocks, newID())
	must(t, e)
	if _, e = a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, newID()); e == nil {
		t.Fatal("未拒绝过期预览")
	}
	c, e = a.FinalizeChapter(p, StoryFinal{Chapter: c.ID, Version: c.Version, Operation: newID(), Facts: []StoryEntry{{Name: "新甲", Block: "a"}}})
	must(t, e)
	plan, e = a.PreviewUndoChange(p, r.ID)
	must(t, e)
	if plan.Entries != 1 || plan.Summaries < 1 {
		t.Fatal("缺少定稿影响", plan)
	}
	_, e = db.Exec("UPDATE ai_runs SET data=json_set(data,'$.request.observer','读者') WHERE id=?", r.ID)
	must(t, e)
	hidden, e := a.PreviewUndoChange(p, r.ID)
	must(t, e)
	if hidden.Entries != 0 || hidden.Summaries != 0 {
		t.Fatal("受限视角泄露未披露的记录数量")
	}
	_, e = db.Exec("UPDATE ai_runs SET data=json_set(data,'$.request.observer','作者') WHERE id=?", r.ID)
	must(t, e)
	must(t, a.SaveSummary(p, StorySummary{Chapter: c.ID, Revision: c.RevisionID, Observer: "作者", Text: "预览后锁定的摘要", Locked: true}))
	if _, e = a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, newID()); e == nil {
		t.Fatal("正文不变但摘要已修改，撤销未重新确认")
	}
	plan, e = a.PreviewUndoChange(p, r.ID)
	must(t, e)
	_, e = db.Exec("UPDATE story_entries SET body=json_set(body,'$.name','改后事实') WHERE revision=?", c.RevisionID)
	must(t, e)
	if _, e = a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, newID()); e == nil {
		t.Fatal("关联事实发生变化仍允许撤销")
	}
	must(t, a.SaveSummary(p, StorySummary{Chapter: c.ID, Revision: c.RevisionID, Observer: "作者", Text: "重新确认", Locked: true}))
	plan, e = a.PreviewUndoChange(p, r.ID)
	must(t, e)
	op := newID()
	got, e := a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, op)
	must(t, e)
	if !slices.Equal(got.Blocks, []Block{{"a", "甲"}, {"b", "手改"}, {"c", "丙"}}) {
		t.Fatal(got)
	}
	retry, e := a.UndoChangeAt(p, r.ID, plan.Version, plan.Snapshot, op)
	must(t, e)
	if retry.Version != got.Version || got.Version != c.Version+1 {
		t.Fatal("撤销未保持幂等")
	}
	history, e := a.ListRevisions(p, c.ID)
	must(t, e)
	if len(history) < 3 || history[0].Source != "撤销 AI 采纳" || history[1].Version != c.Version {
		t.Fatal(history)
	}
	s, e := a.GetSummary(p, c.ID, "作者")
	must(t, e)
	if !s.Stale {
		t.Fatal("未使旧摘要过期")
	}
}

func TestUndoStructure(t *testing.T) {
	a, b, c, d := Block{"a", "甲"}, Block{"b", "乙"}, Block{"c", "丙"}, Block{"d", "手改"}
	before := []Block{a, b}
	added := []Block{a, b, c}
	if plan := inverseEdit(before, added, []Block{a, b, c, d}); plan.Conflict != "" || !slices.Equal(plan.blocks, []Block{a, b, d}) {
		t.Fatal(plan)
	}
	if plan := inverseEdit(before, added, []Block{a, b, {"d", "丙"}}); plan.Conflict == "" {
		t.Fatal("文字相同但段落标识不同")
	}
	if plan := inverseEdit(added, before, []Block{d, a, b}); plan.Conflict != "" || !slices.Equal(plan.blocks, []Block{d, a, b, c}) {
		t.Fatal(plan)
	}
	if plan := inverseEdit(added, before, []Block{a, b, d}); plan.Conflict == "" {
		t.Fatal("原合段位置已有新内容")
	}
	if plan := inverseEdit(before, added, []Block{c}); plan.Conflict == "" {
		t.Fatal("撤销不能使正文没有任何段落")
	}
}
