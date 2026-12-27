package main

import (
	"database/sql"
	"errors"
	"golang.org/x/sys/windows"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// 写锁随进程退出自动释放，后开的窗口只绑定 Reader。
func acquireWriter(root string) (*os.File, error) {
	f, e := os.OpenFile(filepath.Join(root, "写入锁"), os.O_RDWR|os.O_CREATE, 0600)
	if e != nil {
		return nil, e
	}
	e = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if e == nil {
		return f, nil
	}
	f.Close()
	if errors.Is(e, windows.ERROR_LOCK_VIOLATION) {
		return nil, nil
	}
	return nil, e
}
func readOnlyDB(path string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(path), RawQuery: "mode=ro&_pragma=query_only(1)"}
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	var v int
	if e = db.QueryRow("PRAGMA user_version").Scan(&v); e == nil && v != 1 {
		e = errors.New("作品格式不兼容")
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	return db, nil
}

type Reader struct{ app *App }

func (r *Reader) ListProjects() ([]Project, error)         { return r.app.ListProjects() }
func (r *Reader) ListSections(p string) ([]Section, error) { return r.app.ListSections(p) }
func (r *Reader) ReadChapter(p, c string) (Chapter, error) { return r.app.readChapter(p, c) }
func (r *Reader) ExportProject(p, c string, md bool) (bool, error) {
	return r.app.ExportProject(p, c, md)
}

// 作品格式保持兼容，升级仅在应用库中新增编辑位置表。
func upgradeEditor(db *sql.DB, path string) error {
	var old bool
	e := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='preferences') AND NOT EXISTS(SELECT 1 FROM sqlite_master WHERE name='editor_positions')`).Scan(&old)
	if e != nil {
		return e
	}
	if old {
		file := path + ".升级前"
		temp := file + "." + newID()
		defer os.Remove(temp)
		if _, e = db.Exec("VACUUM INTO ?", temp); e != nil {
			return e
		}
		copy, e := readOnlyDB(temp)
		if e != nil {
			return e
		}
		var check string
		e = copy.QueryRow("PRAGMA integrity_check").Scan(&check)
		copy.Close()
		if e != nil || check != "ok" {
			return errors.New("升级前快照校验失败，已保留原库")
		}
		if e = os.Rename(temp, file); e != nil {
			return e
		}
	}
	_, e = db.Exec(`CREATE TABLE IF NOT EXISTS editor_positions(project TEXT,chapter TEXT,version INTEGER,start INTEGER,finish INTEGER,PRIMARY KEY(project,chapter))`)
	return e
}

type Cursor struct {
	Start   int `json:"start"`
	End     int `json:"end"`
	Version int `json:"version"`
}

func (a *App) SaveCursor(id, cid string, m Cursor) error {
	c, e := a.readChapter(id, cid)
	if e != nil {
		return e
	}
	lines := make([]string, len(c.Blocks))
	for i, b := range c.Blocks {
		lines[i] = b.Text
	}
	text := strings.Join(lines, "\n")
	if c.Version != m.Version || m.Start < 0 || m.End < m.Start || byteAt(text, m.Start) < 0 || byteAt(text, m.End) < 0 {
		return errors.New("选区已变化")
	}
	_, e = a.db.Exec("INSERT OR REPLACE INTO editor_positions VALUES(?,?,?,?,?)", id, cid, m.Version, m.Start, m.End)
	return e
}
func (a *App) GetCursor(id, cid string) (m Cursor, e error) {
	c, e := a.readChapter(id, cid)
	if e != nil {
		return m, e
	}
	e = a.db.QueryRow("SELECT version,start,finish FROM editor_positions WHERE project=? AND chapter=? AND version=?", id, cid, c.Version).Scan(&m.Version, &m.Start, &m.End)
	if e == sql.ErrNoRows {
		e = nil
	}
	return
}
