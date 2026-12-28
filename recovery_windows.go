package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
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
	if e = db.QueryRow("PRAGMA user_version").Scan(&v); e == nil && (v < 1 || v > formatVersion) {
		e = errors.New("作品格式不兼容")
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	return db, nil
}

func openDesktop(root string) *App {
	a, err := openApp(root)
	if err == nil {
		if a.readOnly {
			return a
		}
		if _, err = a.GetPreferences(); err == nil {
			return a
		}
		a.close()
		err = fmt.Errorf("无法读取应用偏好，请保留应用库并检查备份。%w", err)
	}
	return &App{ctx: context.Background(), root: root, books: make(map[string]*sql.DB), readOnly: true, recovery: err.Error()}
}

type Reader struct{ app *App }

func (r *Reader) RecoveryReason() string { return r.app.recovery }
func (r *Reader) PickFolder() (bool, error) {
	a := r.app
	if a.recovery == "" {
		return false, errors.New("仅启动恢复时可选择目录")
	}
	path, e := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "只读打开作品库所在目录"})
	if e != nil || path == "" {
		return false, e
	}
	files, e := os.ReadDir(path)
	if e != nil {
		return false, e
	}
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".db")
		if ok && validBook.MatchString(id) && !f.IsDir() {
			a.mu.Lock()
			defer a.mu.Unlock()
			for _, db := range a.books {
				db.Close()
			}
			clear(a.books)
			a.root = path
			return true, nil
		}
	}
	return false, errors.New("该目录没有心笔作品库，请选择含作品数据库的文件夹")
}

func (a *App) ExportReadable(id string) (bool, error) {
	reader := &App{ctx: a.ctx, root: a.root, books: make(map[string]*sql.DB), readOnly: true}
	defer reader.close()
	text, err := reader.rescueText(id)
	if err != nil {
		return false, err
	}
	return a.writeFile("心笔抢救副本", ".txt", []byte(text))
}

func (a *App) rescueText(id string) (string, error) {
	db, err := a.project(id)
	if err != nil {
		return "", err
	}
	rows, err := db.Query(`SELECT title,blocks_json,words FROM sections LEFT JOIN drafts ON id=chapter_id ORDER BY sort_key`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var text strings.Builder
	text.WriteString("【抢救副本】正文可能不完整，请对照备份核实。\n\n")
	readable := false
	for rows.Next() {
		var title string
		var raw []byte
		var words *int
		if err = rows.Scan(&title, &raw, &words); err != nil {
			return "", err
		}
		text.WriteString(title + "\n")
		if raw == nil {
			text.WriteString("【缺少正文】\n\n")
			continue
		}
		blocks, decodeErr := decodeBlocks(string(raw), words)
		if decodeErr != nil {
			text.WriteString("【正文异常，请核对原稿】\n")
			var parts []json.RawMessage
			if json.Unmarshal(raw, &parts) != nil {
				continue
			}
			for _, part := range parts {
				var b struct{ Text *string }
				if json.Unmarshal(part, &b) == nil && b.Text != nil {
					text.WriteString(*b.Text + "\n")
					readable = true
				} else {
					text.WriteString("【段落无法读取】\n")
				}
			}
			text.WriteByte('\n')
			continue
		}
		for _, b := range blocks {
			text.WriteString(b.Text + "\n")
		}
		text.WriteByte('\n')
		readable = true
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	if !readable {
		return "", errors.New("没有可读取的正文，请保留原库并核对备份")
	}
	return text.String(), nil
}

func (r *Reader) ListProjects() ([]Project, error)         { return r.app.ListProjects() }
func (r *Reader) ListSections(p string) ([]Section, error) { return r.app.ListSections(p) }
func (r *Reader) ReadChapter(p, c string) (Chapter, error) { return r.app.readChapter(p, c) }
func (r *Reader) ExportProject(p, c string, md bool) (bool, error) {
	return r.app.ExportProject(p, c, md)
}

const formatVersion = 3

// 下标即目标格式。旧版可能已建好部分表，但仍标为格式 1。
var applicationSteps = [formatVersion + 1]string{
	1: `CREATE TABLE IF NOT EXISTS preferences(id INTEGER PRIMARY KEY,data TEXT NOT NULL);
 INSERT OR IGNORE INTO preferences VALUES(1,'{"fontSize":17,"lineHeight":2,"offline":false}');`,
	2: "CREATE TABLE IF NOT EXISTS editor_positions(project TEXT,chapter TEXT,version INTEGER,start INTEGER,finish INTEGER,PRIMARY KEY(project,chapter));",
	3: modelSchema,
}

var storySteps = [formatVersion + 1]string{
	1: schema,
	2: "DROP TRIGGER IF EXISTS story_changed; DROP TRIGGER IF EXISTS story_reordered;" + storySchema +
		"INSERT OR IGNORE INTO story_dependencies SELECT * FROM summary_sources_now;",
	// 旧库无法判断哪些受限视角的摘要已因披露时间变动而过时。
	3: librarySchema + runSchema + invalidateOldSummaries,
}

const invalidateOldSummaries = "UPDATE summaries SET stale=1 WHERE observer<>'作者';"

func migrationSQL(steps [formatVersion + 1]string, from int) (string, error) {
	var sql strings.Builder
	for i := from + 1; i <= formatVersion; i++ {
		if strings.TrimSpace(steps[i]) == "" {
			return "", fmt.Errorf("缺少格式 %d 的迁移脚本", i)
		}
		sql.WriteString(steps[i])
		fmt.Fprintf(&sql, "\nPRAGMA user_version=%d;\n", i)
	}
	return sql.String(), nil
}

func upgradeDatabase(db *sql.DB, backup string, steps [formatVersion + 1]string) error {
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v < 0 || v > formatVersion {
		return errors.New("数据库版本不兼容")
	}
	if v == formatVersion {
		return nil
	}
	script, err := migrationSQL(steps, v)
	if err != nil {
		return err
	}
	if v > 0 {
		return migrateChecked(db, backup, script)
	}
	var empty bool
	if err := db.QueryRow("SELECT NOT EXISTS(SELECT 1 FROM sqlite_master)").Scan(&empty); err != nil {
		return err
	}
	if !empty {
		return errors.New("数据库缺少格式编号，请先核对备份")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(script); err != nil {
		return err
	}
	return tx.Commit()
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
