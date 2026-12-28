package creation

import (
	"database/sql"
	"errors"
	"strings"

	"heartpen-ai/internal/store"
)

type Cursor struct {
	Start   int `json:"start"`
	End     int `json:"end"`
	Version int `json:"version"`
}

func (a *Creation) SaveCursor(id, cid string, m Cursor) error {
	c, e := LoadChapter(a, id, cid)
	if e != nil {
		return e
	}
	lines := make([]string, len(c.Blocks))
	for i, b := range c.Blocks {
		lines[i] = b.Text
	}
	text := strings.Join(lines, "\n")
	if c.Version != m.Version || m.Start < 0 || m.End < m.Start || store.ByteAt(text, m.Start) < 0 || store.ByteAt(text, m.End) < 0 {
		return errors.New("选区已变化")
	}
	_, e = a.Store.DB.Exec("INSERT OR REPLACE INTO editor_positions VALUES(?,?,?,?,?)", id, cid, m.Version, m.Start, m.End)
	return e
}

func (a *Creation) GetCursor(id, cid string) (m Cursor, e error) {
	c, e := LoadChapter(a, id, cid)
	if e != nil {
		return m, e
	}
	e = a.Store.DB.QueryRow("SELECT version,start,finish FROM editor_positions WHERE project=? AND chapter=? AND version=?", id, cid, c.Version).Scan(&m.Version, &m.Start, &m.End)
	if e == sql.ErrNoRows {
		e = nil
	}
	return
}
