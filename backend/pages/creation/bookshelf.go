package creation

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/models"
)

type Creation struct {
	Store   *store.State
	Library *library.Library
	Models  *models.Models
	Impact  PurgeImpact
}

type Project struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Mode    string `json:"mode"`
	Summary string `json:"summary"`
	Genre   string `json:"genre"`
	Target  int    `json:"target"`
	Status  string `json:"status"`
	LastID  string `json:"lastId"`
	Edited  string `json:"edited"`
	Words   int    `json:"words"`
}

func ValidProject(p Project) bool {
	return strings.TrimSpace(p.Title) != "" && len(p.Title) <= 512 && len(p.Summary) <= 100000 && len(p.Genre) <= 512 && p.Target >= 0 && p.Target <= 1000000000 && (p.Mode == "长篇" || p.Mode == "中长篇" || p.Mode == "短篇")
}

// 新建和恢复都在独立文件内完成，整部作品校验通过后才出现在书架。
func Create(a *Creation, p Project, fill func(*sql.Tx) error) (Project, error) {
	if !ValidProject(p) {
		return Project{}, errors.New("请检查书名、篇幅和目标字数")
	}
	p.Title = strings.TrimSpace(p.Title)
	p.ID = store.NewID()
	p.Edited = store.NowText()
	p.Status = "在写"
	file := filepath.Join(a.Store.Root, p.ID+".db")
	temp := file + ".pending"
	db, e := store.Database(temp, true)
	if e != nil {
		return Project{}, e
	}
	defer os.Remove(temp)
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		return Project{}, e
	}
	defer tx.Rollback()
	script, e := store.MigrationSQL(store.StorySteps, 0)
	if e != nil {
		return Project{}, e
	}
	if _, e = tx.Exec(script); e != nil {
		return Project{}, e
	}
	if _, e = tx.Exec("INSERT INTO project_meta VALUES(?,?,?,?,?,?,?,?,?)", p.ID, p.Title, p.Mode, p.Genre, p.Summary, p.Target, p.Status, p.LastID, p.Edited); e != nil {
		return Project{}, e
	}
	if e = fill(tx); e != nil {
		return Project{}, e
	}
	if e = tx.Commit(); e != nil {
		return Project{}, e
	}
	if e = db.Close(); e != nil {
		return Project{}, e
	}
	if e = os.Rename(temp, file); e != nil {
		return Project{}, e
	}
	return a.OpenProject(p.ID)
}

func (a *Creation) CreateProject(p Project) (Project, error) {
	return NewStory(a, p, []Section{{Title: "第一章"}}, [][]store.Block{{{ID: store.NewID(), Text: ""}}})
}

func NewStory(a *Creation, p Project, sections []Section, blocks [][]store.Block) (Project, error) {
	p.LastID = store.NewID()
	return Create(a, p, func(tx *sql.Tx) error {
		for i, s := range sections {
			s.ID = store.NewID()
			if i == 0 {
				s.ID = p.LastID
			}
			if e := insertSection(tx, s, blocks[i]); e != nil {
				return e
			}
		}
		return nil
	})
}

func Metadata(a *Creation, id string) (p Project, e error) {
	db, e := a.Store.Project(id)
	if e != nil {
		return p, e
	}
	e = db.QueryRow("SELECT *, (SELECT coalesce(sum(words),0) FROM drafts) FROM project_meta WHERE id=?", id).Scan(&p.ID, &p.Title, &p.Mode, &p.Genre, &p.Summary, &p.Target, &p.Status, &p.LastID, &p.Edited, &p.Words)
	if e == nil {
		e = CheckChapters(db)
	}
	if e == nil {
		e = CheckBodies(db, false)
	}
	return
}

func (a *Creation) ListProjects() ([]Project, error) {
	list := []Project{}
	a.Store.Mu.Lock()
	root := a.Store.Root
	a.Store.Mu.Unlock()
	files, e := os.ReadDir(root)
	if e != nil {
		return nil, e
	}
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".db")
		if !ok || !store.ValidBook.MatchString(id) {
			continue
		}
		p, e := Metadata(a, id)
		if e != nil {
			if p.Title == "" {
				p.Title = "无法读取作品 " + id
			}
			p.ID, p.Summary, p.Status = id, e.Error(), "异常"
		}
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Edited > list[j].Edited })
	return list, nil
}

func (a *Creation) OpenProject(id string) (Project, error) {
	p, e := Metadata(a, id)
	if e != nil {
		return p, e
	}
	if p.Status != "在写" {
		return p, errors.New("请先还原作品")
	}
	a.Store.Mu.Lock()
	a.Store.Active = id
	a.Store.Mu.Unlock()
	return p, nil
}

func (a *Creation) CloseProject() {
	models.StopModels(a.Models)
	library.ClearAnalysis(a.Library, "")
	a.Store.Confirmation.Lock()
	a.Store.Confirmation.Token = ""
	a.Store.Confirmation.Unlock()
	a.Store.Mu.Lock()
	a.Store.Active = ""
	a.Store.Mu.Unlock()
}

func (a *Creation) UpdateProject(p Project) error {
	if !ValidProject(p) {
		return errors.New("请检查作品信息")
	}
	db, e := a.Store.Project(p.ID)
	if e != nil {
		return e
	}
	tx, e := store.BeginEdit(db)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("UPDATE project_meta SET title=?,genre=?,summary=?,mode=?,target=?,edited=?", strings.TrimSpace(p.Title), p.Genre, p.Summary, p.Mode, p.Target, store.NowText()); e != nil {
		return e
	}
	return tx.Commit()
}
