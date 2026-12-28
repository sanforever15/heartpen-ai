package creation_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/graph"
)

func TestRestoreMovedBlock(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 1)
	old, e := a.CreateRevision(p, ids[0], 0, []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "乙"}}, store.NewID())
	testutil.Must(t, e)
	now, e := a.SaveDraft(p, ids[0], old.Version, []store.Block{{ID: "x", Text: "序"}, {ID: "a", Text: "甲"}, {ID: "b", Text: "乙改"}}, store.NewID())
	testutil.Must(t, e)
	restored, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{1}, store.NewID())
	testutil.Must(t, e)
	if !slices.Equal(restored.Blocks, []store.Block{{ID: "x", Text: "序"}, {ID: "a", Text: "甲"}, {ID: "b", Text: "乙"}}) {
		t.Errorf("历史稿第二段乙选择恢复，实际 %v", restored.Blocks)
	}
}

func TestRestoreReplayAfterReopen(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 1)
	old, e := a.CreateRevision(p, ids[0], 0, []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "乙"}}, store.NewID())
	testutil.Must(t, e)
	now, e := a.SaveDraft(p, ids[0], old.Version, []store.Block{{ID: "a", Text: "甲"}}, store.NewID())
	testutil.Must(t, e)
	op := store.NewID()
	first, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{1}, op)
	testutil.Must(t, e)
	_, e = a.SaveDraft(p, ids[0], first.Version, []store.Block{{ID: "a", Text: "后续人工修改"}, first.Blocks[1]}, store.NewID())
	testutil.Must(t, e)
	testutil.Must(t, a.Store.Books[p].Close())
	delete(a.Store.Books, p)
	again, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{1}, op)
	if e != nil || first.RevisionID != again.RevisionID || first.Version != again.Version || !slices.Equal(first.Blocks, again.Blocks) {
		t.Errorf("同一请求重试未返回首次回执，错误 %v", e)
	}
	if _, e = a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, nil, op); e == nil {
		t.Fatal("不同的恢复请求复用了操作号")
	}
	current, e := creation.LoadChapter(a.Creation, p, ids[0])
	testutil.Must(t, e)
	if current.Version != first.Version+1 || current.Blocks[0].Text != "后续人工修改" {
		t.Fatal(current)
	}
}

func TestRestoreDeletedBlocks(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 1)
	old, e := a.CreateRevision(p, ids[0], 0, []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "乙"}, {ID: "c", Text: "丙"}, {ID: "d", Text: "丁"}}, store.NewID())
	testutil.Must(t, e)
	for _, blocks := range [][]store.Block{{{ID: "x", Text: "新稿"}}, {{ID: "d", Text: "丁"}, {ID: "a", Text: "甲"}}, {{ID: "a", Text: "甲"}, {ID: "d", Text: "丁"}}} {
		now, e := a.ReadChapter(p, ids[0])
		testutil.Must(t, e)
		now, e = a.SaveDraft(p, ids[0], now.Version, blocks, store.NewID())
		testutil.Must(t, e)
		for _, invalid := range [][]int{{-1}, {4}, {2, 2}} {
			if _, e = a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, invalid, store.NewID()); e == nil {
				t.Fatal(invalid)
			}
		}
		got, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{2, 1}, store.NewID())
		if blocks[0].ID == "a" {
			testutil.Must(t, e)
			if !slices.Equal(got.Blocks, old.Blocks) {
				t.Fatal(got)
			}
		} else if e == nil {
			t.Fatal("无可靠位置时不应插入", got)
		}
	}
}

func TestRestoreNonSequential(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 1)
	old, e := a.CreateRevision(p, ids[0], 0, []store.Block{{ID: "a", Text: "甲"}, {ID: "b", Text: "乙"}, {ID: "c", Text: "丙"}}, store.NewID())
	testutil.Must(t, e)
	now, e := a.SaveDraft(p, ids[0], old.Version, []store.Block{{ID: "a", Text: "甲"}}, store.NewID())
	testutil.Must(t, e)
	op := store.NewID()
	first, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{2}, op)
	testutil.Must(t, e)
	again, e := a.RestoreRevision(p, ids[0], now.Version, old.RevisionID, []int{2}, op)
	if e != nil || !slices.Equal(first.Blocks, again.Blocks) {
		t.Errorf("当前一段，恢复历史第三段后立即重试，错误 %v", e)
	}
}

func TestRestart(t *testing.T) {
	root := filepath.Join(t.TempDir(), "写作 #1")
	a, e := desktop.Open(root)
	testutil.Must(t, e)
	p, e := a.CreateProject(creation.Project{Title: "雾港", Mode: "长篇"})
	testutil.Must(t, e)
	q, e := a.CreateProject(creation.Project{Title: "短", Mode: "短篇"})
	testutil.Must(t, e)
	c, e := a.ReadChapter(p.ID, p.LastID)
	testutil.Must(t, e)
	if _, e = a.ReadChapter(q.ID, p.LastID); e == nil {
		t.Fatal("串稿")
	}
	if _, e = a.Store.Project("../"); e == nil {
		t.Fatal("越界")
	}
	first := []store.Block{{ID: store.NewID(), Text: "中文🌧️"}, {ID: store.NewID(), Text: "第二段"}}
	r, e := a.SaveDraft(p.ID, c.ID, c.Version, first, "一次")
	testutil.Must(t, e)
	retry, e := a.SaveDraft(p.ID, c.ID, c.Version, first, "一次")
	testutil.Must(t, e)
	if retry.Version != r.Version {
		t.Fatal("重复保存")
	}
	if _, e = a.SaveDraft(p.ID, c.ID, c.Version, []store.Block{{ID: store.NewID(), Text: "改"}}, "一次"); e == nil {
		t.Fatal("操作重用")
	}
	if _, e = a.SaveDraft(p.ID, c.ID, c.Version, first, "两次"); e == nil {
		t.Fatal("版本冲突")
	}
	r, e = a.CreateRevision(p.ID, c.ID, r.Version, first, "手动")
	testutil.Must(t, e)
	_, e = a.SaveDraft(p.ID, c.ID, r.Version, []store.Block{{ID: store.NewID(), Text: "修改"}}, "改")
	testutil.Must(t, e)
	s, e := a.SaveSection(p.ID, creation.Section{Title: "第二章"})
	testutil.Must(t, e)
	p.Mode, p.Title = "中长篇", "雾港新稿"
	testutil.Must(t, a.UpdateProject(p))
	_, e = a.ReadChapter(p.ID, s.ID)
	testutil.Must(t, e)
	desktop.Close(a)
	a, e = desktop.Open(root)
	testutil.Must(t, e)
	defer desktop.Close(a)
	opened, e := a.OpenProject(p.ID)
	testutil.Must(t, e)
	if opened.LastID != s.ID || opened.Mode != "中长篇" || opened.Title != "雾港新稿" {
		t.Fatal(opened)
	}
	current, e := a.ReadChapter(p.ID, c.ID)
	testutil.Must(t, e)
	if current.Blocks[0].Text != "修改" {
		t.Fatal(current)
	}
	restored, e := a.RestoreRevision(p.ID, c.ID, current.Version, r.RevisionID, nil, "恢复")
	testutil.Must(t, e)
	if restored.Blocks[0] != first[0] {
		t.Fatal(restored)
	}
	history, e := a.ListRevisions(p.ID, c.ID)
	testutil.Must(t, e)
	if len(history) < 3 {
		t.Fatal("未备份恢复前的草稿")
	}
}

func TestSaveReplayAfterReopen(t *testing.T) {
	for _, manual := range []bool{false, true} {
		t.Run(fmt.Sprint(manual), func(t *testing.T) {
			root := t.TempDir()
			a, e := desktop.Open(root)
			testutil.Must(t, e)
			p, e := a.CreateProject(creation.Project{Title: "雾港", Mode: "长篇"})
			testutil.Must(t, e)
			cid := p.LastID
			save := func(b *desktop.App, op string, blocks []store.Block) (creation.Chapter, error) {
				if manual {
					return b.CreateRevision(p.ID, cid, 0, blocks, op)
				}
				return b.SaveDraft(p.ID, cid, 0, blocks, op)
			}
			op := store.NewID()
			old := []store.Block{{ID: "p", Text: "甲"}}
			first, e := save(a, op, old)
			testutil.Must(t, e)
			_, e = a.SaveSection(p.ID, creation.Section{ID: cid, Title: "新标题", Volume: "第二卷", Outline: "新章纲"})
			testutil.Must(t, e)
			later, e := a.SaveDraft(p.ID, cid, first.Version, []store.Block{{ID: "p", Text: "乙"}}, store.NewID())
			testutil.Must(t, e)
			db, e := a.Store.Project(p.ID)
			testutil.Must(t, e)
			later.Updated = "2030-01-01 12:00:00"
			_, e = db.Exec("UPDATE drafts SET updated_at=? WHERE chapter_id=?", later.Updated, cid)
			testutil.Must(t, e)
			before, e := a.ListRevisions(p.ID, cid)
			testutil.Must(t, e)
			desktop.Close(a)
			b, e := desktop.Open(root)
			testutil.Must(t, e)
			defer desktop.Close(b)
			got, e := save(b, op, old)
			testutil.Must(t, e)
			if !reflect.DeepEqual(got, first) {
				t.Errorf("重试混入新章信息：%+v，原结果 %+v", got, first)
			}
			if _, e = save(b, op, []store.Block{{ID: "p", Text: "不同"}}); e == nil {
				t.Fatal("旧操作号接受了不同内容")
			}
			actual, e := b.ReadChapter(p.ID, cid)
			testutil.Must(t, e)
			after, e := b.ListRevisions(p.ID, cid)
			testutil.Must(t, e)
			if !reflect.DeepEqual(actual, later) || !slices.Equal(before, after) {
				t.Fatal("重试改变了现稿或修订")
			}
		})
	}
}

func TestLegacySaveReplay(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	op := store.NewID()
	blocks := []store.Block{{ID: "p", Text: "甲"}}
	first, e := a.SaveDraft(p, c[0], 0, blocks, op)
	testutil.Must(t, e)
	db, e := a.Store.Project(p)
	testutil.Must(t, e)
	_, e = db.Exec("DELETE FROM story_receipts WHERE operation=?", op)
	testutil.Must(t, e)
	if _, e = a.SaveDraft(p, c[0], 0, blocks, op); e == nil || !strings.Contains(e.Error(), "重新加载") {
		t.Errorf("缺少回执应提示核对现稿，得到 %v", e)
	}
	got, e := a.ReadChapter(p, c[0])
	testutil.Must(t, e)
	if !reflect.DeepEqual(got, first) {
		t.Fatal("旧操作重试改变了现稿")
	}
}

func TestLongNovel(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	p, e := a.CreateProject(creation.Project{Title: "百万字", Mode: "长篇"})
	testutil.Must(t, e)
	var reads, writes []time.Duration
	for i := range 500 {
		s := creation.Section{ID: p.LastID}
		if i > 0 {
			s, e = a.SaveSection(p.ID, creation.Section{Title: "章"})
			testutil.Must(t, e)
		}
		start := time.Now()
		_, e = a.ReadChapter(p.ID, s.ID)
		testutil.Must(t, e)
		reads = append(reads, time.Since(start))
		start = time.Now()
		_, e = a.SaveDraft(p.ID, s.ID, 0, []store.Block{{ID: store.NewID(), Text: strings.Repeat("笔", 2000)}}, store.NewID())
		testutil.Must(t, e)
		writes = append(writes, time.Since(start))
		if i == 1 {
			_, e = a.MoveSection(p.ID, s.ID, -1)
			testutil.Must(t, e)
		}
	}
	books, e := a.ListProjects()
	testutil.Must(t, e)
	if books[0].Words != 1000000 {
		t.Fatal(books)
	}
	slices.Sort(reads)
	slices.Sort(writes)
	t.Log("500 章，Go 读取 P95", reads[474], "写入 P95", writes[474])
	db, e := a.Store.Project(p.ID)
	testutil.Must(t, e)
	tx, e := db.Begin()
	testutil.Must(t, e)
	defer tx.Rollback()
	for i := range 12000 {
		entry := store.StoryEntry{ID: fmt.Sprint(i), Kind: "人物", Name: fmt.Sprint("人物", i), Status: "已确认", From: p.LastID}
		if i >= 2000 {
			entry.Kind = "关系"
			entry.Layer = "人际"
			entry.Left = fmt.Sprint(i % 2000)
			entry.Right = fmt.Sprint((i + i/2000) % 2000)
		}
		raw, e := json.Marshal(entry)
		testutil.Must(t, e)
		_, e = tx.Exec("INSERT INTO story_entries(id,chapter,body) VALUES(?,?,?)", entry.ID, p.LastID, string(raw))
		testutil.Must(t, e)
	}
	testutil.Must(t, tx.Commit())
	start := time.Now()
	g, e := a.QueryGraph(p.ID, p.LastID, "作者", graph.GraphFilter{})
	testutil.Must(t, e)
	if len(g.Nodes) != 2000 || len(g.Edges) != 10000 {
		t.Fatal(len(g.Nodes), len(g.Edges))
	}
	t.Log("全图查询", time.Since(start))
}
