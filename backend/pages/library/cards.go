package library

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"heartpen-ai/internal/store"
)

func (a *Library) SaveNote(book, id, title string) (string, error) {
	return a.SaveChapterNote(book, id, -1, title)
}

func (a *Library) SaveChapterNote(book, id string, chapter int, title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 512 {
		return "", errors.New("请核对素材卡标题")
	}
	r, err := a.GetAnalysisRun(book, id)
	if err != nil || r.Status != "completed" {
		return "", errGrant
	}
	if len(r.Results) > 0 {
		if chapter < 0 || chapter >= len(r.Results) || r.Results[chapter].Status != "completed" {
			return "", errors.New("请选择已完成分析的章节")
		}
		r.ChapterAnalysis = r.Results[chapter]
	} else if chapter != -1 {
		return "", errors.New("本次分析为单章")
	}
	tx, err := a.editLibrary(book)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	note := store.NewID()
	if _, err = tx.Exec("INSERT INTO notes VALUES(?,?,?,?)", note, title, r.Body, r.Evidence); err != nil {
		return "", err
	}
	if err = libraryChanged(tx.Exec("INSERT INTO note_sources SELECT ?,source_id FROM grants g WHERE source_id=? AND revision=? AND "+LocalRights, note, r.source, r.Revision, LibraryToday())); err != nil {
		return "", err
	}
	return note, tx.Commit()
}

func (a *Library) SearchNotes(book, q string) ([]LibraryNote, error) {
	db, err := LibraryDB(a, book)
	if err != nil {
		return nil, err
	}
	if len(q) > 512 {
		return nil, errors.New("检索词过长")
	}
	return queryNotes(db, "", "", q)
}

func queryNotes(db *sql.DB, id, dest, q string) ([]LibraryNote, error) {
	rows, err := db.Query(`SELECT n.id,n.title,n.body,n.evidence,group_concat(g.revision,',' ORDER BY s.source_id) FROM notes n JOIN note_sources s ON n.id=s.note_id LEFT JOIN grants g ON s.source_id=g.source_id
 WHERE (?='' OR n.id=?) AND instr(lower(n.title||n.body||n.evidence),lower(?))>0
 GROUP BY n.id HAVING count(*)=sum(CASE WHEN `+LocalRights+` AND (?='' OR json_extract(g.rights,'$.destination')=?) THEN 1 ELSE 0 END)
 ORDER BY n.rowid DESC`, id, id, q, LibraryToday(), dest, dest)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	notes := []LibraryNote{}
	for rows.Next() {
		var n LibraryNote
		if err = rows.Scan(&n.ID, &n.Title, &n.Body, &n.Evidence, &n.Revision); err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

func LibraryContext(db *sql.DB, ids []string, dest string) (string, error) {
	if len(ids) == 0 {
		return "", nil
	}
	if strings.TrimSpace(dest) == "" || len(ids) > 20 {
		return "", errGrant
	}
	var notes []LibraryNote
	for _, id := range ids {
		if id == "" {
			return "", errGrant
		}
		found, err := queryNotes(db, id, dest, "")
		if err != nil || len(found) != 1 {
			return "", errGrant
		}
		notes = append(notes, found[0])
	}
	data, err := json.Marshal(notes)
	return string(data), err
}
