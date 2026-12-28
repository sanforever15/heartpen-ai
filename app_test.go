package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func TestRestoreMovedBlock(t *testing.T) {
	a, p, ids := storyFixture(t, 1)
	old, e := a.CreateRevision(p, ids[0], 0, []Block{{"a", "甲"}, {"b", "乙"}}, newID())
	must(t, e)
	now, e := a.SaveDraft(p, ids[0], old.Version, []Block{{"x", "序"}, {"a", "甲"}, {"b", "乙改"}}, newID())
	must(t, e)
	restored, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{1}, newID())
	must(t, e)
	if !slices.Equal(restored.Blocks, []Block{{"x", "序"}, {"a", "甲"}, {"b", "乙"}}) {
		t.Errorf("历史稿第二段乙选择恢复，实际 %v", restored.Blocks)
	}
}
func TestRestoreReplayAfterReopen(t *testing.T) {
	a, p, ids := storyFixture(t, 1)
	old, e := a.CreateRevision(p, ids[0], 0, []Block{{"a", "甲"}, {"b", "乙"}}, newID())
	must(t, e)
	now, e := a.SaveDraft(p, ids[0], old.Version, []Block{{"a", "甲"}}, newID())
	must(t, e)
	op := newID()
	first, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{1}, op)
	must(t, e)
	_, e = a.SaveDraft(p, ids[0], first.Version, []Block{{"a", "后续人工修改"}, first.Blocks[1]}, newID())
	must(t, e)
	must(t, a.books[p].Close())
	delete(a.books, p)
	again, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{1}, op)
	if e != nil || first.RevisionID != again.RevisionID || first.Version != again.Version || !slices.Equal(first.Blocks, again.Blocks) {
		t.Errorf("同一请求重试未返回首次回执，错误 %v", e)
	}
	if _, e = a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, nil, op); e == nil {
		t.Fatal("不同的恢复请求复用了操作号")
	}
	current, e := a.readChapter(p, ids[0])
	must(t, e)
	if current.Version != first.Version+1 || current.Blocks[0].Text != "后续人工修改" {
		t.Fatal(current)
	}
}

func TestRestoreDeletedBlocks(t *testing.T) {
	a, p, ids := storyFixture(t, 1)
	old, e := a.CreateRevision(p, ids[0], 0, []Block{{"a", "甲"}, {"b", "乙"}, {"c", "丙"}, {"d", "丁"}}, newID())
	must(t, e)
	for _, blocks := range [][]Block{{{"x", "新稿"}}, {{"d", "丁"}, {"a", "甲"}}, {{"a", "甲"}, {"d", "丁"}}} {
		now, e := a.ReadChapter(p, ids[0])
		must(t, e)
		now, e = a.SaveDraft(p, ids[0], now.Version, blocks, newID())
		must(t, e)
		for _, invalid := range [][]int{{-1}, {4}, {2, 2}} {
			if _, e = a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, invalid, newID()); e == nil {
				t.Fatal(invalid)
			}
		}
		got, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{2, 1}, newID())
		if blocks[0].ID == "a" {
			must(t, e)
			if !slices.Equal(got.Blocks, old.Blocks) {
				t.Fatal(got)
			}
		} else if e == nil {
			t.Fatal("无可靠位置时不应插入", got)
		}
	}
}
func TestRestoreNonSequential(t *testing.T) {
	a, p, ids := storyFixture(t, 1)
	old, e := a.CreateRevision(p, ids[0], 0, []Block{{"a", "甲"}, {"b", "乙"}, {"c", "丙"}}, newID())
	must(t, e)
	now, e := a.SaveDraft(p, ids[0], old.Version, []Block{{"a", "甲"}}, newID())
	must(t, e)
	op := newID()
	first, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{2}, op)
	must(t, e)
	again, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{2}, op)
	if e != nil || !slices.Equal(first.Blocks, again.Blocks) {
		t.Errorf("当前一段，恢复历史第三段后立即重试，错误 %v", e)
	}
}

func TestRestart(t *testing.T) {
	root := filepath.Join(t.TempDir(), "写作 #1")
	a, e := openApp(root)
	must(t, e)
	p, e := a.CreateProject(Project{Title: "雾港", Mode: "长篇"})
	must(t, e)
	q, e := a.CreateProject(Project{Title: "短", Mode: "短篇"})
	must(t, e)
	c, e := a.ReadChapter(p.ID, p.LastID)
	must(t, e)
	if _, e = a.ReadChapter(q.ID, p.LastID); e == nil {
		t.Fatal("串稿")
	}
	if _, e = a.project("../"); e == nil {
		t.Fatal("越界")
	}
	first := []Block{{newID(), "中文🌧️"}, {newID(), "第二段"}}
	r, e := a.SaveDraft(p.ID, c.ID, c.Version, first, "一次")
	must(t, e)
	retry, e := a.SaveDraft(p.ID, c.ID, c.Version, first, "一次")
	must(t, e)
	if retry.Version != r.Version {
		t.Fatal("重复保存")
	}
	if _, e = a.SaveDraft(p.ID, c.ID, c.Version, []Block{{newID(), "改"}}, "一次"); e == nil {
		t.Fatal("操作重用")
	}
	if _, e = a.SaveDraft(p.ID, c.ID, c.Version, first, "两次"); e == nil {
		t.Fatal("版本冲突")
	}
	r, e = a.CreateRevision(p.ID, c.ID, r.Version, first, "手动")
	must(t, e)
	_, e = a.SaveDraft(p.ID, c.ID, r.Version, []Block{{newID(), "修改"}}, "改")
	must(t, e)
	s, e := a.SaveSection(p.ID, Section{Title: "第二章"})
	must(t, e)
	p.Mode, p.Title = "中长篇", "雾港新稿"
	must(t, a.UpdateProject(p))
	_, e = a.ReadChapter(p.ID, s.ID)
	must(t, e)
	a.close()
	a, e = openApp(root)
	must(t, e)
	defer a.close()
	opened, e := a.OpenProject(p.ID)
	must(t, e)
	if opened.LastID != s.ID || opened.Mode != "中长篇" || opened.Title != "雾港新稿" {
		t.Fatal(opened)
	}
	current, e := a.ReadChapter(p.ID, c.ID)
	must(t, e)
	if current.Blocks[0].Text != "修改" {
		t.Fatal(current)
	}
	restored, e := a.RestoreRevision(p.ID, c.ID, current.Version, r.RevisionID, nil, "恢复")
	must(t, e)
	if restored.Blocks[0] != first[0] {
		t.Fatal(restored)
	}
	history, e := a.ListRevisions(p.ID, c.ID)
	must(t, e)
	if len(history) < 3 {
		t.Fatal("未备份恢复前的草稿")
	}
}
func TestLongNovel(t *testing.T) {
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	p, e := a.CreateProject(Project{Title: "百万字", Mode: "长篇"})
	must(t, e)
	var reads, writes []time.Duration
	for i := range 500 {
		s := Section{ID: p.LastID}
		if i > 0 {
			s, e = a.SaveSection(p.ID, Section{Title: "章"})
			must(t, e)
		}
		start := time.Now()
		_, e = a.ReadChapter(p.ID, s.ID)
		must(t, e)
		reads = append(reads, time.Since(start))
		start = time.Now()
		_, e = a.SaveDraft(p.ID, s.ID, 0, []Block{{newID(), strings.Repeat("笔", 2000)}}, newID())
		must(t, e)
		writes = append(writes, time.Since(start))
		if i == 1 {
			_, e = a.MoveSection(p.ID, s.ID, -1)
			must(t, e)
		}
	}
	books, e := a.ListProjects()
	must(t, e)
	if books[0].Words != 1000000 {
		t.Fatal(books)
	}
	slices.Sort(reads)
	slices.Sort(writes)
	t.Log("500 章，Go 读取 P95", reads[474], "写入 P95", writes[474])
	db, e := a.project(p.ID)
	must(t, e)
	tx, e := db.Begin()
	must(t, e)
	defer tx.Rollback()
	for i := range 12000 {
		entry := StoryEntry{ID: fmt.Sprint(i), Kind: "人物", Name: fmt.Sprint("人物", i), Status: "已确认", From: p.LastID}
		if i >= 2000 {
			entry.Kind = "关系"
			entry.Layer = "人际"
			entry.Left = fmt.Sprint(i % 2000)
			entry.Right = fmt.Sprint((i + i/2000) % 2000)
		}
		raw, e := json.Marshal(entry)
		must(t, e)
		_, e = tx.Exec("INSERT INTO story_entries(id,chapter,body) VALUES(?,?,?)", entry.ID, p.LastID, string(raw))
		must(t, e)
	}
	must(t, tx.Commit())
	start := time.Now()
	g, e := a.QueryGraph(p.ID, p.LastID, "作者", GraphFilter{})
	must(t, e)
	if len(g.Nodes) != 2000 || len(g.Edges) != 10000 {
		t.Fatal(len(g.Nodes), len(g.Edges))
	}
	t.Log("全图查询", time.Since(start))
}
