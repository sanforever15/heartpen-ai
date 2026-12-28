package main

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

func (a *App) SetProjectStatus(id, status string) error {
	if status != "在写" && status != "归档" && status != "回收站" {
		return errors.New("作品状态无效")
	}
	db, e := a.project(id)
	if e != nil {
		return e
	}
	_, e = db.Exec("UPDATE project_meta SET status=?,edited=?", status, nowText())
	return e
}
func (a *App) PurgeProject(id, title, token string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	i := a.impact
	a.impact = PurgeImpact{}
	db := a.books[id]
	if db == nil || a.readOnly || a.active == id || token == "" || token != i.Token || id != i.ID || title != i.Title || !time.Now().Before(i.expires) {
		return errors.New("确认已失效，请重新核对回收站作品")
	}
	var same bool
	if e := db.QueryRow("SELECT status='回收站' AND title=? AND total_changes()=? FROM project_meta WHERE id=?", title, i.version, id).Scan(&same); e != nil || !same {
		return errors.New("作品已变更，请重新预览")
	}
	if e := db.Close(); e != nil {
		return e
	}
	delete(a.books, id)
	return os.Remove(filepath.Join(a.root, id+".db"))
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
