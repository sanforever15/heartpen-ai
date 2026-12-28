package main

import (
	"database/sql"
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// 单写窗口只保留最新一次预览。事务内复查本连接和其他连接的修改。
type confirmation struct {
	sync.Mutex
	token             string
	target            []string
	version, external int64
	expires           time.Time
}

func (c *confirmation) issue(tx *sql.Tx, target ...string) (string, error) {
	c.Lock()
	defer c.Unlock()
	c.token = ""
	if err := tx.QueryRow("SELECT total_changes(),data_version FROM pragma_data_version").Scan(&c.version, &c.external); err != nil {
		return "", err
	}
	c.token, c.target, c.expires = newID(), target, time.Now().Add(2*time.Minute)
	return c.token, nil
}

func (c *confirmation) consume(tx *sql.Tx, token string, target ...string) error {
	c.Lock()
	defer c.Unlock()
	invalid := errors.New("确认已失效或作品有变动，请重新预览")
	if token == "" || token != c.token {
		return invalid
	}
	c.token = ""
	if !slices.Equal(c.target, target) || !time.Now().Before(c.expires) {
		return invalid
	}
	var same bool
	if err := tx.QueryRow("SELECT total_changes()=? AND data_version=? FROM pragma_data_version", c.version, c.external).Scan(&same); err != nil {
		return err
	}
	if !same {
		return invalid
	}
	return nil
}

type PurgeImpact struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Token     string `json:"token"`
	Chapters  int    `json:"chapters"`
	Revisions int    `json:"revisions"`
	version   int64
	expires   time.Time
}

func (a *App) PreviewImpact(id string) (PurgeImpact, error) {
	db, e := a.project(id)
	if e != nil {
		return PurgeImpact{}, e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active == id || a.readOnly {
		return PurgeImpact{}, errors.New("请在写入窗口关闭作品后操作")
	}
	i := PurgeImpact{ID: id, Token: newID(), expires: time.Now().Add(2 * time.Minute)}
	e = db.QueryRow("SELECT title,total_changes(),(SELECT count(*) FROM sections),(SELECT count(*) FROM revisions) FROM project_meta WHERE id=? AND status='回收站'", id).Scan(&i.Title, &i.version, &i.Chapters, &i.Revisions)
	if e != nil {
		return PurgeImpact{}, errors.New("请核对回收站中的作品")
	}
	a.impact = i
	return i, nil
}

func verifyRestore(raw []byte) (Project, error) {
	dir, e := os.MkdirTemp("", "心笔备份校验-")
	if e != nil {
		return Project{}, e
	}
	defer os.RemoveAll(dir)
	tmp, e := openApp(dir)
	if e != nil {
		return Project{}, e
	}
	defer tmp.close()
	return tmp.restore(raw)
}
func (a *App) VerifyBackup() (Project, error) {
	path, e := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "仅校验备份", Filters: []runtime.FileFilter{{DisplayName: "心笔备份", Pattern: "*.heartpen"}}})
	if e != nil || path == "" {
		return Project{}, e
	}
	raw, e := readLimited(path, maxArchiveFile)
	if e != nil {
		return Project{}, e
	}
	return verifyRestore(raw)
}
func (a *App) rangeText(book, first, last string, md bool) (string, error) {
	db, e := a.project(book)
	if e != nil {
		return "", e
	}
	tx, e := db.Begin()
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	rows, e := tx.Query("SELECT id FROM sections WHERE sort_key BETWEEN (SELECT sort_key FROM sections WHERE id=?) AND (SELECT sort_key FROM sections WHERE id=?) ORDER BY sort_key", first, last)
	if e != nil {
		return "", e
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return "", e
		}
		ids = append(ids, id)
	}
	if e = rows.Err(); e != nil {
		return "", e
	}
	if len(ids) == 0 {
		return "", errors.New("请按目录顺序选择起止章节")
	}
	var out strings.Builder
	for _, id := range ids {
		c, e := chapterRow(tx, id)
		if e == sql.ErrNoRows {
			return "", errors.New("导出范围内有章节缺少正文，请核对原库或备份")
		}
		if e != nil {
			return "", e
		}
		if md {
			out.WriteString("## ")
		}
		out.WriteString(c.Title + "\n")
		for _, b := range c.Blocks {
			out.WriteString(b.Text + "\n")
		}
		out.WriteByte('\n')
	}
	return out.String(), nil
}
func (a *App) ExportRange(book, first, last string, md bool) (bool, error) {
	text, e := a.rangeText(book, first, last, md)
	if e != nil {
		return false, e
	}
	ext := ".txt"
	if md {
		ext = ".md"
	}
	return a.writeFile("心笔正文", ext, []byte(text))
}
