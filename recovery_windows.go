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
	const schema = "CREATE TABLE IF NOT EXISTS editor_positions(project TEXT,chapter TEXT,version INTEGER,start INTEGER,finish INTEGER,PRIMARY KEY(project,chapter))"
	if old {
		return migrateChecked(db, path+".升级前", schema)
	}
	_, e = db.Exec(schema)
	return e
}

// 在快照中演练并回滚，原库使用同一段 SQL，在提交前重新核查。
func migrateChecked(db *sql.DB, backup, schema string) error {
	tmp := backup + "." + newID()
	defer os.Remove(tmp)
	if _, err := db.Exec("VACUUM INTO ?", tmp); err != nil {
		return err
	}
	trial, err := database(tmp, false)
	if err != nil {
		return err
	}
	apply := func(target *sql.DB, commit bool) error {
		tx, err := target.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.Exec(schema); err != nil {
			return err
		}
		var ok bool
		if err = tx.QueryRow("SELECT (SELECT * FROM pragma_integrity_check)='ok' AND NOT EXISTS(SELECT 1 FROM pragma_foreign_key_check)").Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return errors.New("升级校验失败，已保留原库")
		}
		if !commit {
			return tx.Rollback()
		}
		return tx.Commit()
	}
	err = apply(trial, false)
	closeErr := trial.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if _, err = os.Stat(backup); err == nil {
		backup += "." + newID()
	} else if !os.IsNotExist(err) {
		return err
	}
	if err = os.Rename(tmp, backup); err != nil {
		return err
	}
	return apply(db, true)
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
