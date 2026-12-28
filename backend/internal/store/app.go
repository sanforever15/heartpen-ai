package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type State struct {
	Lock         *os.File
	ReadOnly     bool
	Recovery     string
	Ctx          context.Context
	Root         string
	DB           *sql.DB
	Mu           sync.Mutex
	Books        map[string]*sql.DB
	Active       string
	Confirmation confirmation
}

type Preferences struct {
	Offline    bool    `json:"offline"`
	FontSize   int     `json:"fontSize"`
	LineHeight float64 `json:"lineHeight"`
}

func NewID() string { var b [16]byte; rand.Read(b[:]); return fmt.Sprintf("%x", b) }

func NowText() string { return time.Now().Format("2006-01-02 15:04:05") }

var ValidBook = regexp.MustCompile("^[a-f0-9]{32}$")

func Database(path string, create bool) (*sql.DB, error) {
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
	if e = db.QueryRow("PRAGMA user_version").Scan(&v); e == nil && (v < 0 || v > FormatVersion) {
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

func Open(root string) (*State, error) {
	if e := os.MkdirAll(root, 0700); e != nil {
		return nil, e
	}
	lock, e := acquireWriter(root)
	if e != nil {
		return nil, e
	}
	a := &State{Ctx: context.Background(), Root: root, Books: make(map[string]*sql.DB), Lock: lock, ReadOnly: lock == nil}
	if a.ReadOnly {
		return a, nil
	}
	path := filepath.Join(root, "应用.db")
	db, e := Database(path, true)
	if e != nil {
		lock.Close()
		return nil, e
	}
	if e = UpgradeDatabase(db, path+".升级前", ApplicationSteps); e != nil {
		db.Close()
		lock.Close()
		return nil, e
	}
	a.DB = db
	return a, nil
}

func (a *State) Close() {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	for _, db := range a.Books {
		db.Close()
	}
	if a.DB != nil {
		a.DB.Close()
	}
	if a.Lock != nil {
		a.Lock.Close()
	}
}

func (a *State) ActiveProject() string { a.Mu.Lock(); defer a.Mu.Unlock(); return a.Active }

func (a *State) Project(id string) (*sql.DB, error) {
	if !ValidBook.MatchString(id) {
		return nil, errors.New("作品编号无效")
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if db := a.Books[id]; db != nil {
		return db, nil
	}
	path := filepath.Join(a.Root, id+".db")
	var db *sql.DB
	var e error
	if a.ReadOnly {
		db, e = ReadOnlyDB(path)
	} else {
		db, e = Database(path, false)
		if e == nil {
			if e = UpgradeDatabase(db, path+".记忆升级前", StorySteps); e != nil {
				db.Close()
				return nil, e
			}
		}
	}
	if e == nil {
		a.Books[id] = db
	}
	return db, e
}

// 非正文编辑只更新书架时间，保留上次阅读位置。
func CommitEdit(tx *sql.Tx) error {
	if _, err := tx.Exec("UPDATE project_meta SET edited=?", NowText()); err != nil {
		return err
	}
	return tx.Commit()
}

func BeginEdit(db *sql.DB) (*sql.Tx, error) {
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
