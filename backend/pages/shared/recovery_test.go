package shared_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/memory"
)

func checkFormat(t *testing.T, db *sql.DB, want int) {
	t.Helper()
	var v int
	testutil.Must(t, db.QueryRow("PRAGMA user_version").Scan(&v))
	if v != want {
		t.Fatalf("数据库格式为 %d，预期 %d", v, want)
	}
}

func TestUpgradeExistingStory(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 2)
	ch := testutil.MemoryFinal(t, a, p, ids[0], "渡船")
	testutil.MemoryFinal(t, a, p, ids[1], "彼岸")
	db, e := a.Store.Project(p)
	testutil.Must(t, e)
	path := filepath.Join(a.Store.Root, p+".db")
	_, e = db.Exec("PRAGMA user_version=1")
	testutil.Must(t, e)
	testutil.Must(t, db.Close())
	delete(a.Store.Books, p)
	reader, e := store.ReadOnlyDB(path)
	testutil.Must(t, e)
	checkFormat(t, reader, 1)
	testutil.Must(t, reader.Close())
	for range 2 {
		db, e = a.Store.Project(p)
		testutil.Must(t, e)
		checkFormat(t, db, store.FormatVersion)
		got, e := creation.ChapterRow(db, ch.ID)
		testutil.Must(t, e)
		if got.Blocks[0] != ch.Blocks[0] || got.Version != ch.Version {
			t.Fatal(got)
		}
		var n int
		testutil.Must(t, db.QueryRow("SELECT count(*) FROM story_dependencies").Scan(&n))
		if n != 1 {
			t.Fatal("依赖损坏", n)
		}
		testutil.Must(t, db.Close())
		delete(a.Store.Books, p)
	}
	snaps, e := filepath.Glob(path + ".记忆升级前*")
	testutil.Must(t, e)
	if len(snaps) != 1 {
		t.Fatal(snaps)
	}
}

func TestUpgradeLazyTables(t *testing.T) {
	root := t.TempDir()
	a, e := desktop.Open(root)
	testutil.Must(t, e)
	p, e := a.CreateProject(creation.Project{Title: "旧库", Mode: "短篇"})
	testutil.Must(t, e)
	ch := testutil.MemoryFinal(t, a, p.ID, p.LastID, "仍在雾港。")
	testutil.Must(t, a.SaveSummary(p.ID, memory.StorySummary{Chapter: p.LastID, Revision: ch.RevisionID, Observer: "读者", Text: "旧版可能含提前披露的内容"}))
	_, e = a.Store.DB.Exec("INSERT INTO model_budget VALUES('CNY',88,1)")
	testutil.Must(t, e)
	_, e = a.Store.Books[p.ID].Exec("INSERT INTO catalog_entries VALUES('b','保留这本书','','','本地',1)")
	testutil.Must(t, e)
	_, e = a.Store.DB.Exec("DROP TABLE IF EXISTS model_ops; PRAGMA user_version=2")
	testutil.Must(t, e)
	_, e = a.Store.Books[p.ID].Exec("DROP TABLE IF EXISTS ai_runs;PRAGMA user_version=2")
	testutil.Must(t, e)
	desktop.Close(a)
	a, e = desktop.Open(root)
	testutil.Must(t, e)
	defer desktop.Close(a)
	db, e := a.Store.Project(p.ID)
	testutil.Must(t, e)
	s, e := a.GetSummary(p.ID, p.LastID, "读者")
	testutil.Must(t, e)
	if !s.Stale || s.Text != "" {
		t.Fatal(s)
	}
	var name string
	testutil.Must(t, db.QueryRow("SELECT title FROM catalog_entries WHERE id='b'").Scan(&name))
	account, e := a.QueryUsage()
	testutil.Must(t, e)
	if name != "保留这本书" || account.Budgets["CNY"].Amount != 88 {
		t.Fatal("升级丢失书目或预算")
	}
	for d, tables := range map[*sql.DB][]string{a.Store.DB: {"model_provider", "model_task", "model_ops", "model_usage", "model_payments", "model_budget"}, db: {"ai_runs", "catalog_entries", "grants", "notes", "sources", "note_sources"}} {
		checkFormat(t, d, 3)
		for _, name := range tables {
			var count int
			testutil.Must(t, d.QueryRow("SELECT count(*) FROM "+name).Scan(&count))
		}
	}
}

func TestUpgradeFuture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "新版.db")
	db, e := sql.Open("sqlite", path)
	testutil.Must(t, e)
	_, e = db.Exec("PRAGMA user_version=999")
	testutil.Must(t, e)
	defer db.Close()
	if rw, e := store.Database(path, false); e == nil {
		rw.Close()
		t.Fatal("新版可写")
	}
	if ro, e := store.ReadOnlyDB(path); e == nil {
		ro.Close()
		t.Fatal("新版可读")
	}
	checkFormat(t, db, 999)
}

func TestUpgradeGap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "空库.db")
	db, e := store.Database(path, true)
	testutil.Must(t, e)
	defer db.Close()
	steps := store.ApplicationSteps
	steps[1] = ""
	if store.UpgradeDatabase(db, path+".升级前", steps) == nil {
		t.Fatal("跳过了缺失的迁移")
	}
	checkFormat(t, db, 0)
}

func TestUpgradeRejectsBrokenReference(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "应用.db")
	db, err := sql.Open("sqlite", path)
	testutil.Must(t, err)
	defer db.Close()
	_, err = db.Exec(`PRAGMA foreign_keys=OFF; PRAGMA user_version=1;
	CREATE TABLE preferences(id INTEGER PRIMARY KEY,data TEXT);
	CREATE TABLE links(id INTEGER REFERENCES preferences(id)); INSERT INTO links VALUES(9);`)
	testutil.Must(t, err)
	if a, err := desktop.Open(root); err == nil {
		desktop.Close(a)
		t.Fatal("错误外键通过迁移")
	}
	var n int
	testutil.Must(t, db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='editor_positions'").Scan(&n))
	if n != 0 {
		t.Fatal("失败的升级修改了原库")
	}
	checkFormat(t, db, 1)
}

func TestUpgradeAndCursor(t *testing.T) {
	root := t.TempDir()
	old, e := sql.Open("sqlite", filepath.Join(root, "应用.db"))
	testutil.Must(t, e)
	_, e = old.Exec(`CREATE TABLE preferences(id INTEGER PRIMARY KEY,data TEXT NOT NULL); INSERT INTO preferences VALUES(1,'{"fontSize":18,"lineHeight":2,"offline":true}');PRAGMA user_version=1;`)
	testutil.Must(t, e)
	testutil.Must(t, old.Close())
	a, e := desktop.Open(root)
	testutil.Must(t, e)
	prefs, e := a.Store.GetPreferences()
	testutil.Must(t, e)
	if !prefs.Offline || prefs.FontSize != 18 {
		t.Fatal("升级后设置丢失")
	}
	if _, e = os.Stat(filepath.Join(root, "应用.db.升级前")); e != nil {
		t.Fatal(e)
	}
	p, e := a.CreateProject(creation.Project{Title: "光标", Mode: "短篇"})
	testutil.Must(t, e)
	c, e := a.SaveDraft(p.ID, p.LastID, 0, []store.Block{{ID: "p", Text: "风🌧"}, {ID: "b", Text: "云"}}, store.NewID())
	testutil.Must(t, e)
	mark := creation.Cursor{Start: 1, End: 5, Version: c.Version}
	testutil.Must(t, a.SaveCursor(p.ID, c.ID, mark))
	if a.SaveCursor(p.ID, c.ID, creation.Cursor{Start: 2, End: 3, Version: c.Version}) == nil {
		t.Fatal("代理对中间不可定位")
	}
	desktop.Close(a)
	a, e = desktop.Open(root)
	testutil.Must(t, e)
	defer desktop.Close(a)
	got, e := a.GetCursor(p.ID, c.ID)
	testutil.Must(t, e)
	checkFormat(t, a.Store.DB, store.FormatVersion)
	checkFormat(t, a.Store.Books[p.ID], store.FormatVersion)
	if got != mark {
		t.Fatal(got)
	}
	_, e = a.SaveDraft(p.ID, c.ID, c.Version, []store.Block{{ID: "p", Text: "改"}}, store.NewID())
	testutil.Must(t, e)
	got, e = a.GetCursor(p.ID, c.ID)
	testutil.Must(t, e)
	if got != (creation.Cursor{}) {
		t.Fatal("不能恢复过期选区")
	}
}

func TestRecoveryReader(t *testing.T) {
	root := t.TempDir()
	a, e := desktop.Open(root)
	testutil.Must(t, e)
	p, e := a.CreateProject(creation.Project{Title: "幸存手稿", Mode: "中长篇"})
	testutil.Must(t, e)
	_, e = a.SaveDraft(p.ID, p.LastID, 0, []store.Block{{ID: "x", Text: "仍可导出"}}, store.NewID())
	testutil.Must(t, e)
	desktop.Close(a)
	path := filepath.Join(root, "应用.db")
	testutil.Must(t, os.WriteFile(path, []byte("损坏的应用库"), 0600))
	r := desktop.OpenDesktop(root)
	defer desktop.Close(r)
	if !r.Store.ReadOnly || r.Store.DB != nil || r.Store.Recovery == "" {
		t.Fatal("未退回只读模式")
	}
	text, e := creation.RangeText(r.Creation, p.ID, p.LastID, p.LastID, false)
	testutil.Must(t, e)
	if !strings.Contains(text, "仍可导出") {
		t.Fatal(text)
	}
	if _, e = r.Store.Books[p.ID].Exec("DELETE FROM drafts"); e == nil {
		t.Fatal("只读恢复写入原库")
	}
	raw, e := os.ReadFile(path)
	testutil.Must(t, e)
	if string(raw) != "损坏的应用库" {
		t.Fatal("覆盖原库")
	}
}

func TestRecoveryMissingPreferences(t *testing.T) {
	root := t.TempDir()
	a, e := desktop.Open(root)
	testutil.Must(t, e)
	_, e = a.Store.DB.Exec("DELETE FROM preferences")
	testutil.Must(t, e)
	desktop.Close(a)
	r := desktop.OpenDesktop(root)
	defer desktop.Close(r)
	if !r.Store.ReadOnly || r.Store.Recovery == "" {
		t.Fatal("缺少应用配置时仍进入写作窗口")
	}
}

func TestSecondWindow(t *testing.T) {
	root := t.TempDir()
	a, e := desktop.Open(root)
	testutil.Must(t, e)
	p, e := a.CreateProject(creation.Project{Title: "窗口", Mode: "短篇"})
	testutil.Must(t, e)
	b, e := desktop.Open(root)
	testutil.Must(t, e)
	defer desktop.Close(b)
	if !b.Store.ReadOnly {
		t.Fatal("重复获得写锁")
	}
	db, e := b.Store.Project(p.ID)
	testutil.Must(t, e)
	if _, e = db.Exec("UPDATE drafts SET version=123"); e == nil {
		t.Fatal("只读库接受了写入")
	}
	_, e = a.SaveDraft(p.ID, p.LastID, 0, []store.Block{{ID: "p", Text: "写入成功"}}, store.NewID())
	testutil.Must(t, e)
	c, e := creation.LoadChapter(b.Creation, p.ID, p.LastID)
	testutil.Must(t, e)
	if c.Blocks[0].Text != "写入成功" {
		t.Fatal("未读取已提交内容")
	}
	desktop.Close(a)
	d, e := desktop.Open(root)
	testutil.Must(t, e)
	defer desktop.Close(d)
	if d.Store.ReadOnly {
		t.Fatal("锁未释放")
	}
}

func TestWriteInterrupted(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	p, e := a.CreateProject(creation.Project{Title: "中断", Mode: "长篇"})
	testutil.Must(t, e)
	db, e := a.Store.Project(p.ID)
	testutil.Must(t, e)
	_, e = db.Exec("CREATE TRIGGER stopped BEFORE INSERT ON operations BEGIN SELECT RAISE(ABORT,'模拟写入中断'); END")
	testutil.Must(t, e)
	if _, e = a.CreateRevision(p.ID, p.LastID, 0, []store.Block{{ID: "p", Text: "未提交"}}, store.NewID()); e == nil {
		t.Fatal("中断后返回成功")
	}
	c, e := a.ReadChapter(p.ID, p.LastID)
	testutil.Must(t, e)
	rev, e := a.ListRevisions(p.ID, c.ID)
	testutil.Must(t, e)
	if c.Version != 0 || c.Blocks[0].Text != "" || len(rev) > 0 {
		t.Fatal("有未回滚数据")
	}
}
