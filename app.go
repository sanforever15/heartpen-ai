package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type App struct {
	lock         *os.File
	readOnly     bool
	recovery     string
	ctx          context.Context
	root         string
	db           *sql.DB
	mu           sync.Mutex
	books        map[string]*sql.DB
	active       string
	models       modelState
	library      libraryJobs
	impact       PurgeImpact
	confirmation confirmation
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
type Preferences struct {
	Offline    bool    `json:"offline"`
	FontSize   int     `json:"fontSize"`
	LineHeight float64 `json:"lineHeight"`
}

func newID() string   { var b [16]byte; rand.Read(b[:]); return fmt.Sprintf("%x", b) }
func nowText() string { return time.Now().Format("2006-01-02 15:04:05") }

var validBook = regexp.MustCompile("^[a-f0-9]{32}$")

func database(path string, create bool) (*sql.DB, error) {
	if !create {
		if _, e := os.Stat(path); e != nil {
			return nil, e
		}
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	var v int
	if e = db.QueryRow("PRAGMA user_version").Scan(&v); e == nil && (v < 0 || v > formatVersion) {
		e = errors.New("数据库版本较新，请升级心笔AI")
	}
	if e == nil && v == 0 && !create {
		e = errors.New("数据库缺少格式编号，请先核对备份")
	}
	if e == nil {
		_, e = db.Exec("PRAGMA foreign_keys=ON; PRAGMA busy_timeout=3000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;")
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	return db, nil
}

func openApp(root string) (*App, error) {
	if e := os.MkdirAll(root, 0700); e != nil {
		return nil, e
	}
	lock, e := acquireWriter(root)
	if e != nil {
		return nil, e
	}
	a := &App{ctx: context.Background(), root: root, books: make(map[string]*sql.DB), lock: lock, readOnly: lock == nil}
	if a.readOnly {
		return a, nil
	}
	path := filepath.Join(root, "应用.db")
	db, e := database(path, true)
	if e != nil {
		lock.Close()
		return nil, e
	}
	if e = upgradeDatabase(db, path+".升级前", applicationSteps); e != nil {
		db.Close()
		lock.Close()
		return nil, e
	}
	a.db = db
	return a, nil
}
func (a *App) close() {
	a.stopModels()
	a.stopLibrary()
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, db := range a.books {
		db.Close()
	}
	if a.db != nil {
		a.db.Close()
	}
	if a.lock != nil {
		a.lock.Close()
	}
}
func (a *App) GetPreferences() (p Preferences, e error) {
	var s string
	if e = a.db.QueryRow("SELECT data FROM preferences WHERE id=1").Scan(&s); e == nil {
		e = json.Unmarshal([]byte(s), &p)
	}
	return
}
func (a *App) offline() bool { p, e := a.GetPreferences(); return e != nil || p.Offline }
func (a *App) SavePreferences(p Preferences) error {
	if p.FontSize < 12 || p.FontSize > 36 || p.LineHeight < 1 || p.LineHeight > 3 {
		return errors.New("字号或行距超出范围")
	}
	data, e := json.Marshal(p)
	if e != nil {
		return e
	}
	_, e = a.db.Exec("UPDATE preferences SET data=? WHERE id=1", string(data))
	if e == nil && p.Offline {
		a.stopModels()
	}
	return e
}
func (a *App) activeProject() string { a.mu.Lock(); defer a.mu.Unlock(); return a.active }
func (a *App) project(id string) (*sql.DB, error) {
	if !validBook.MatchString(id) {
		return nil, errors.New("作品编号无效")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if db := a.books[id]; db != nil {
		return db, nil
	}
	path := filepath.Join(a.root, id+".db")
	var db *sql.DB
	var e error
	if a.readOnly {
		db, e = readOnlyDB(path)
	} else {
		db, e = database(path, false)
		if e == nil {
			if e = upgradeDatabase(db, path+".记忆升级前", storySteps); e != nil {
				db.Close()
				return nil, e
			}
		}
	}
	if e == nil {
		a.books[id] = db
	}
	return db, e
}

const schema = `CREATE TABLE project_meta(id TEXT PRIMARY KEY,title TEXT,mode TEXT,genre TEXT,summary TEXT,target INTEGER,status TEXT,last_id TEXT,edited TEXT);
CREATE TABLE sections(id TEXT PRIMARY KEY,title TEXT NOT NULL,sort_key INTEGER NOT NULL,volume TEXT,outline TEXT);
CREATE INDEX chapter_order ON sections(sort_key);
CREATE TABLE drafts(chapter_id TEXT PRIMARY KEY REFERENCES sections,version INTEGER NOT NULL,blocks_json TEXT NOT NULL,words INTEGER,updated_at TEXT);
CREATE TABLE revisions(id TEXT PRIMARY KEY,chapter_id TEXT REFERENCES sections,version INTEGER,source TEXT,blocks_json TEXT,created_at TEXT);
CREATE INDEX history ON revisions(chapter_id,version);
CREATE TABLE operations(id TEXT PRIMARY KEY,request_hash BLOB,version INTEGER,revision_id TEXT);
CREATE TRIGGER touch AFTER UPDATE OF version ON drafts BEGIN UPDATE project_meta SET edited=NEW.updated_at,last_id=NEW.chapter_id; END;
`

func validProject(p Project) bool {
	return strings.TrimSpace(p.Title) != "" && len(p.Title) <= 512 && len(p.Summary) <= 100000 && len(p.Genre) <= 512 && p.Target >= 0 && p.Target <= 1000000000 && (p.Mode == "长篇" || p.Mode == "中长篇" || p.Mode == "短篇")
}

// 新建和恢复都在独立文件内完成，整部作品校验通过后才出现在书架。
func (a *App) create(p Project, fill func(*sql.Tx) error) (Project, error) {
	if !validProject(p) {
		return Project{}, errors.New("请检查书名、篇幅和目标字数")
	}
	p.Title = strings.TrimSpace(p.Title)
	p.ID = newID()
	p.Edited = nowText()
	p.Status = "在写"
	file := filepath.Join(a.root, p.ID+".db")
	temp := file + ".pending"
	db, e := database(temp, true)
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
	script, e := migrationSQL(storySteps, 0)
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
func (a *App) CreateProject(p Project) (Project, error) {
	return a.newStory(p, []Section{{Title: "第一章"}}, [][]Block{{{newID(), ""}}})
}
func (a *App) newStory(p Project, sections []Section, blocks [][]Block) (Project, error) {
	p.LastID = newID()
	return a.create(p, func(tx *sql.Tx) error {
		for i, s := range sections {
			s.ID = newID()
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
func (a *App) metadata(id string) (p Project, e error) {
	db, e := a.project(id)
	if e != nil {
		return p, e
	}
	e = db.QueryRow("SELECT *, (SELECT coalesce(sum(words),0) FROM drafts) FROM project_meta WHERE id=?", id).Scan(&p.ID, &p.Title, &p.Mode, &p.Genre, &p.Summary, &p.Target, &p.Status, &p.LastID, &p.Edited, &p.Words)
	if e == nil {
		e = checkChapters(db)
	}
	if e == nil {
		e = checkBodies(db, false)
	}
	return
}
func (a *App) ListProjects() ([]Project, error) {
	list := []Project{}
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()
	files, e := os.ReadDir(root)
	if e != nil {
		return nil, e
	}
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".db")
		if !ok || !validBook.MatchString(id) {
			continue
		}
		p, e := a.metadata(id)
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
func (a *App) OpenProject(id string) (Project, error) {
	p, e := a.metadata(id)
	if e != nil {
		return p, e
	}
	if p.Status != "在写" {
		return p, errors.New("请先还原作品")
	}
	a.mu.Lock()
	a.active = id
	a.mu.Unlock()
	return p, nil
}
func (a *App) CloseProject() {
	a.stopModels()
	a.clearAnalysis("")
	a.confirmation.Lock()
	a.confirmation.token = ""
	a.confirmation.Unlock()
	a.mu.Lock()
	a.active = ""
	a.mu.Unlock()
}
func beginEdit(db *sql.DB) (*sql.Tx, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	var active bool
	err = tx.QueryRow("SELECT status='在写' FROM project_meta").Scan(&active)
	if err != nil || !active {
		tx.Rollback()
		if err == nil {
			err = errors.New("请先还原作品再编辑")
		}
		return nil, err
	}
	return tx, nil
}

func (a *App) UpdateProject(p Project) error {
	if !validProject(p) {
		return errors.New("请检查作品信息")
	}
	db, e := a.project(p.ID)
	if e != nil {
		return e
	}
	tx, e := beginEdit(db)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("UPDATE project_meta SET title=?,genre=?,summary=?,mode=?,target=?,edited=?", strings.TrimSpace(p.Title), p.Genre, p.Summary, p.Mode, p.Target, nowText()); e != nil {
		return e
	}
	return tx.Commit()
}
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
