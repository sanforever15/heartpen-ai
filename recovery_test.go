package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func checkFormat(t *testing.T, db *sql.DB, want int) {
	t.Helper()
	var v int
	must(t, db.QueryRow("PRAGMA user_version").Scan(&v))
	if v != want {
		t.Fatalf("数据库格式为 %d，预期 %d", v, want)
	}
}

func TestUpgradeExistingStory(t *testing.T) {
	a, p, ids := storyFixture(t, 2)
	ch := memoryFinal(t, a, p, ids[0], "渡船")
	memoryFinal(t, a, p, ids[1], "彼岸")
	db, e := a.project(p)
	must(t, e)
	path := filepath.Join(a.root, p+".db")
	_, e = db.Exec("PRAGMA user_version=1")
	must(t, e)
	must(t, db.Close())
	delete(a.books, p)
	reader, e := readOnlyDB(path)
	must(t, e)
	checkFormat(t, reader, 1)
	must(t, reader.Close())
	for range 2 {
		db, e = a.project(p)
		must(t, e)
		checkFormat(t, db, 2)
		got, e := chapterRow(db, ch.ID)
		must(t, e)
		if got.Blocks[0] != ch.Blocks[0] || got.Version != ch.Version {
			t.Fatal(got)
		}
		var n int
		must(t, db.QueryRow("SELECT count(*) FROM story_dependencies").Scan(&n))
		if n != 1 {
			t.Fatal("依赖损坏", n)
		}
		must(t, db.Close())
		delete(a.books, p)
	}
	snaps, e := filepath.Glob(path + ".记忆升级前*")
	must(t, e)
	if len(snaps) != 1 {
		t.Fatal(snaps)
	}
}

func TestUpgradeFuture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "新版.db")
	db, e := sql.Open("sqlite", path)
	must(t, e)
	_, e = db.Exec("PRAGMA user_version=999")
	must(t, e)
	defer db.Close()
	if rw, e := database(path, false); e == nil {
		rw.Close()
		t.Fatal("新版可写")
	}
	if ro, e := readOnlyDB(path); e == nil {
		ro.Close()
		t.Fatal("新版可读")
	}
	checkFormat(t, db, 999)
}

func TestUpgradeGap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "空库.db")
	db, e := database(path, true)
	must(t, e)
	defer db.Close()
	steps := applicationSteps
	steps[1] = ""
	if upgradeDatabase(db, path+".升级前", steps) == nil {
		t.Fatal("跳过了缺失的迁移")
	}
	checkFormat(t, db, 0)
}

func TestUpgradeRejectsBrokenReference(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "应用.db")
	db, err := sql.Open("sqlite", path)
	must(t, err)
	defer db.Close()
	_, err = db.Exec(`PRAGMA foreign_keys=OFF; PRAGMA user_version=1;
	CREATE TABLE preferences(id INTEGER PRIMARY KEY,data TEXT);
	CREATE TABLE links(id INTEGER REFERENCES preferences(id)); INSERT INTO links VALUES(9);`)
	must(t, err)
	if a, err := openApp(root); err == nil {
		a.close()
		t.Fatal("错误外键通过迁移")
	}
	var n int
	must(t, db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='editor_positions'").Scan(&n))
	if n != 0 {
		t.Fatal("失败的升级修改了原库")
	}
	checkFormat(t, db, 1)
}

func TestUpgradeAndCursor(t *testing.T) {
	root := t.TempDir()
	old, e := sql.Open("sqlite", filepath.Join(root, "应用.db"))
	must(t, e)
	_, e = old.Exec(`CREATE TABLE preferences(id INTEGER PRIMARY KEY,data TEXT NOT NULL); INSERT INTO preferences VALUES(1,'{"fontSize":18,"lineHeight":2,"offline":true}');PRAGMA user_version=1;`)
	must(t, e)
	must(t, old.Close())
	a, e := openApp(root)
	must(t, e)
	prefs, e := a.GetPreferences()
	must(t, e)
	if !prefs.Offline || prefs.FontSize != 18 {
		t.Fatal("升级后设置丢失")
	}
	if _, e = os.Stat(filepath.Join(root, "应用.db.升级前")); e != nil {
		t.Fatal(e)
	}
	p, e := a.CreateProject(Project{Title: "光标", Mode: "短篇"})
	must(t, e)
	c, e := a.SaveDraft(p.ID, p.LastID, 0, []Block{{"p", "风🌧"}, {"b", "云"}}, newID())
	must(t, e)
	mark := Cursor{Start: 1, End: 5, Version: c.Version}
	must(t, a.SaveCursor(p.ID, c.ID, mark))
	if a.SaveCursor(p.ID, c.ID, Cursor{Start: 2, End: 3, Version: c.Version}) == nil {
		t.Fatal("代理对中间不可定位")
	}
	a.close()
	a, e = openApp(root)
	must(t, e)
	defer a.close()
	got, e := a.GetCursor(p.ID, c.ID)
	must(t, e)
	checkFormat(t, a.db, 2)
	checkFormat(t, a.books[p.ID], 2)
	if got != mark {
		t.Fatal(got)
	}
	_, e = a.SaveDraft(p.ID, c.ID, c.Version, []Block{{"p", "改"}}, newID())
	must(t, e)
	got, e = a.GetCursor(p.ID, c.ID)
	must(t, e)
	if got != (Cursor{}) {
		t.Fatal("不能恢复过期选区")
	}
}
func TestSecondWindow(t *testing.T) {
	root := t.TempDir()
	a, e := openApp(root)
	must(t, e)
	p, e := a.CreateProject(Project{Title: "窗口", Mode: "短篇"})
	must(t, e)
	b, e := openApp(root)
	must(t, e)
	defer b.close()
	if !b.readOnly {
		t.Fatal("重复获得写锁")
	}
	db, e := b.project(p.ID)
	must(t, e)
	if _, e = db.Exec("UPDATE drafts SET version=123"); e == nil {
		t.Fatal("只读库接受了写入")
	}
	_, e = a.SaveDraft(p.ID, p.LastID, 0, []Block{{"p", "写入成功"}}, newID())
	must(t, e)
	c, e := b.readChapter(p.ID, p.LastID)
	must(t, e)
	if c.Blocks[0].Text != "写入成功" {
		t.Fatal("未读取已提交内容")
	}
	a.close()
	d, e := openApp(root)
	must(t, e)
	defer d.close()
	if d.readOnly {
		t.Fatal("锁未释放")
	}
}
func TestWriteInterrupted(t *testing.T) {
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	p, e := a.CreateProject(Project{Title: "中断", Mode: "长篇"})
	must(t, e)
	db, e := a.project(p.ID)
	must(t, e)
	_, e = db.Exec("CREATE TRIGGER stopped BEFORE INSERT ON operations BEGIN SELECT RAISE(ABORT,'模拟写入中断'); END")
	must(t, e)
	if _, e = a.CreateRevision(p.ID, p.LastID, 0, []Block{{"p", "未提交"}}, newID()); e == nil {
		t.Fatal("中断后返回成功")
	}
	c, e := a.ReadChapter(p.ID, p.LastID)
	must(t, e)
	rev, e := a.ListRevisions(p.ID, c.ID)
	must(t, e)
	if c.Version != 0 || c.Blocks[0].Text != "" || len(rev) > 0 {
		t.Fatal("有未回滚数据")
	}
}
