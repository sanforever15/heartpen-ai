package creation

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"heartpen-ai/internal/store"
)

func (a *Creation) SetProjectStatus(id, status string) error {
	if status != "在写" && status != "归档" && status != "回收站" {
		return errors.New("作品状态无效")
	}
	db, e := a.Store.Project(id)
	if e != nil {
		return e
	}
	_, e = db.Exec("UPDATE project_meta SET status=?,edited=?", status, store.NowText())
	return e
}

func (a *Creation) PurgeProject(id, title, token string) error {
	a.Store.Mu.Lock()
	defer a.Store.Mu.Unlock()
	i := a.Impact
	a.Impact = PurgeImpact{}
	db := a.Store.Books[id]
	if db == nil || a.Store.ReadOnly || a.Store.Active == id || token == "" || token != i.Token || id != i.ID || title != i.Title || !time.Now().Before(i.Expires) {
		return errors.New("确认已失效，请重新核对回收站作品")
	}
	var same bool
	if e := db.QueryRow(`SELECT status='回收站' AND title=? AND total_changes()=? AND data_version=?
 FROM project_meta, pragma_data_version WHERE id=?`, title, i.version, i.external, id).Scan(&same); e != nil || !same {
		return errors.New("作品已变更，请重新预览")
	}
	if e := db.Close(); e != nil {
		return e
	}
	delete(a.Store.Books, id)
	return os.Remove(filepath.Join(a.Store.Root, id+".db"))
}

type PurgeImpact struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	Token             string `json:"token"`
	Chapters          int    `json:"chapters"`
	Revisions         int    `json:"revisions"`
	version, external int64
	Expires           time.Time `json:"-"`
}

func (a *Creation) PreviewImpact(id string) (PurgeImpact, error) {
	db, e := a.Store.Project(id)
	if e != nil {
		return PurgeImpact{}, e
	}
	a.Store.Mu.Lock()
	defer a.Store.Mu.Unlock()
	if a.Store.Active == id || a.Store.ReadOnly {
		return PurgeImpact{}, errors.New("请在写入窗口关闭作品后操作")
	}
	i := PurgeImpact{ID: id, Token: store.NewID(), Expires: time.Now().Add(2 * time.Minute)}
	e = db.QueryRow(`SELECT title,total_changes(),data_version,(SELECT count(*) FROM sections),(SELECT count(*) FROM revisions)
 FROM project_meta, pragma_data_version WHERE id=? AND status='回收站'`, id).Scan(&i.Title, &i.version, &i.external, &i.Chapters, &i.Revisions)
	if e != nil {
		return PurgeImpact{}, errors.New("请核对回收站中的作品")
	}
	a.Impact = i
	return i, nil
}
