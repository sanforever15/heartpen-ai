package library

import (
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"heartpen-ai/internal/store"
)

func (g SourceGrant) valid() bool {
	if g.SendChapter && strings.TrimSpace(g.Destination) == "" {
		return false
	}
	if strings.TrimSpace(g.Holder) == "" || strings.TrimSpace(g.Basis) == "" || len(g.Holder)+len(g.Basis)+len(g.Destination) > 4096 {
		return false
	}
	if g.Expires == "" {
		return true
	}
	_, err := time.Parse(time.DateOnly, g.Expires)
	return err == nil && g.Expires >= time.Now().Format(time.DateOnly)
}

var chapterHeader = regexp.MustCompile(`^(?:#{1,6}\s+|第[〇零一二三四五六七八九十百千万两0-9０-９]+[章节回卷部]|(?i:chapter)\s+\d)`)

func splitLibrary(text string) ([]string, [][]string) {
	var titles []string
	var chapters [][]string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) <= 320 && chapterHeader.MatchString(line) {
			titles = append(titles, line)
			chapters = append(chapters, []string{})
			continue
		}
		if len(titles) == 0 {
			titles = []string{"正文"}
			chapters = [][]string{{}}
		}
		i := len(titles) - 1
		chapters[i] = append(chapters[i], line)
	}
	return titles, chapters
}

func (a *Library) AttachSource(book, entry, name, text string, g SourceGrant) (string, error) {
	if !g.valid() || !g.Local {
		return "", errors.New("请提供有效权利说明并允许本地处理")
	}
	if strings.TrimSpace(name) == "" || len(name) > 512 || len(text) > 8<<20 || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", errors.New("仅支持 8 MiB 以内的 UTF-8 纯文本")
	}
	titles, chapters := splitLibrary(text)
	if len(titles) == 0 || len(titles) > 10000 {
		return "", errors.New("请导入包含 1 到 10000 章的文本")
	}
	tx, err := a.editLibrary(book)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	id := store.NewID()
	names, _ := json.Marshal(titles)
	body, _ := json.Marshal(chapters)
	rights, _ := json.Marshal(g)
	res, err := tx.Exec("INSERT INTO sources SELECT ?,id,?,?,? FROM catalog_entries WHERE id=?", id, name, string(names), string(body), entry)
	if err = libraryChanged(res, err); err != nil {
		return "", err
	}
	if _, err = tx.Exec("INSERT INTO grants(source_id,revision,rights) VALUES(?,?,?)", id, store.NewID(), string(rights)); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func libraryChanged(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.New("资料或授权已变更，请刷新")
	}
	return nil
}

func (a *Library) UpdateGrant(book, source, revision string, g SourceGrant) error {
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	if !g.valid() {
		return errors.New("请检查权利说明和许可期限")
	}
	tx, err := a.editLibrary(book)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rights, _ := json.Marshal(g)
	if err = libraryChanged(tx.Exec("UPDATE grants SET revision=?,rights=? WHERE source_id=? AND revision=? AND revoked=''", store.NewID(), string(rights), source, revision)); err != nil {
		return err
	}
	if err = tx.Commit(); err == nil {
		a.invalidateLibrary(book, source, revision)
	}
	return err
}

type RevokeImpact struct {
	Token string `json:"token"`
	Notes int    `json:"notes"`
}

func (a *Library) PreviewRevokeGrant(book, source, revision string) (impact RevokeImpact, err error) {
	db, err := LibraryDB(a, book)
	if err != nil {
		return
	}
	tx, err := db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	err = tx.QueryRow(`SELECT (SELECT count(*) FROM note_sources WHERE source_id=?) FROM grants WHERE source_id=? AND revision=? AND revoked=''`, source, source, revision).Scan(&impact.Notes)
	if err == sql.ErrNoRows {
		return impact, errors.New("授权已变更，请刷新")
	}
	if err != nil {
		return
	}
	impact.Token, err = a.Store.Confirmation.Issue(tx, "撤权", book, source, revision)
	return
}

func (a *Library) RevokeGrant(book, source, revision, token string) error {
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	tx, err := a.editLibrary(book)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = a.Store.Confirmation.Consume(tx, token, "撤权", book, source, revision); err != nil {
		return err
	}
	err = libraryChanged(tx.Exec("UPDATE grants SET revision=?,revoked=? WHERE source_id=? AND revision=? AND revoked=''", store.NewID(), time.Now().Format(time.RFC3339), source, revision))
	if err != nil {
		return err
	}
	for _, query := range []string{
		"UPDATE sources SET chapters='[]',body='[]' WHERE id=?",
		"DELETE FROM note_sources WHERE note_id IN (SELECT note_id FROM note_sources WHERE source_id=?)",
	} {
		if _, err = tx.Exec(query, source); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("DELETE FROM notes WHERE NOT EXISTS(SELECT 1 FROM note_sources WHERE note_id=notes.id)"); err != nil {
		return err
	}
	if err = tx.Commit(); err == nil {
		a.invalidateLibrary(book, source, revision)
	}
	return err
}

func (a *Library) invalidateLibrary(book, source, revision string) {
	ClearAnalysis(a, source)
	for id, v := range a.Models.Jobs.Previews {
		if v.Request.ProjectID == book && strings.Contains(v.Prompt, revision) {
			delete(a.Models.Jobs.Previews, id)
		}
	}
}
