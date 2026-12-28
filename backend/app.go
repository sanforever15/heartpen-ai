package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"regexp"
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
