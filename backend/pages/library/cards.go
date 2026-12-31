package library

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

func (a *Library) SaveNote(book, id, title string) (string, error) {
	return a.SaveChapterNote(book, id, -1, title)
}

type ChapterNote struct {
	Chapter int    `json:"chapter"`
	Title   string `json:"title"`
}

func (a *Library) SaveChapterNote(book, id string, chapter int, title string) (string, error) {
	ids, err := a.SaveChapterNotes(book, id, []ChapterNote{{Chapter: chapter, Title: title}})
	if err != nil {
		return "", err
	}
	return ids[0], nil
}

func (a *Library) SaveChapterNotes(book, id string, items []ChapterNote) ([]string, error) {
	if len(items) == 0 || len(items) > 10000 {
		return nil, errors.New("请选择已核实的章节")
	}
	r, err := a.GetAnalysisRun(book, id)
	if err != nil || r.Status != "completed" {
		return nil, errGrant
	}
	tx, err := a.editLibrary(book)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var source string
	if err = tx.QueryRow("SELECT source_id FROM grants g WHERE source_id=? AND revision=? AND "+LocalRights, r.source, r.Revision, LibraryToday()).Scan(&source); err != nil {
		return nil, errGrant
	}
	ids := make([]string, len(items))
	seen := map[int]bool{}
	for i, item := range items {
		number, title := item.Chapter, strings.TrimSpace(item.Title)
		if title == "" || len(title) > 512 || seen[number] {
			return nil, errors.New("请检查标题和重复选择的章节")
		}
		seen[number] = true
		part := r.ChapterAnalysis
		if len(r.Results) > 0 {
			if number < 0 || number >= len(r.Results) || r.Results[number].Status != "completed" {
				return nil, errors.New("请选择已完成分析的章节")
			}
			part = r.Results[number]
		} else if number != -1 {
			return nil, errors.New("本次分析为单章")
		}
		// 同一轮分析每章一张卡，重试只接受内容相同的原请求。
		note := r.noteSeries() + "-" + strconv.Itoa(number)
		ids[i] = note
		var same bool
		err = tx.QueryRow("SELECT title=? AND body=? AND evidence=? AND source_id=? FROM notes JOIN note_sources ON note_id=id WHERE id=?", title, part.Body, part.Evidence, source, note).Scan(&same)
		if err == nil {
			if !same {
				return nil, errors.New("该章已保存，不能覆盖原素材卡")
			}
			continue
		}
		if err != sql.ErrNoRows {
			return nil, err
		}
		if _, err = tx.Exec("INSERT INTO notes VALUES(?,?,?,?)", note, title, part.Body, part.Evidence); err != nil {
			return nil, err
		}
		if _, err = tx.Exec("INSERT INTO note_sources VALUES(?,?)", note, source); err != nil {
			return nil, err
		}
	}
	return ids, tx.Commit()
}

func (a *Library) SearchNotes(book, q string) ([]LibraryNote, error) {
	db, err := LibraryDB(a, book)
	if err != nil {
		return nil, err
	}
	if len(q) > 512 {
		return nil, errors.New("检索词过长")
	}
	return queryNotes(db, nil, "", q)
}

func (a *Library) ReadNoteRefs(book string, ids []string) ([]LibraryNote, error) {
	db, err := LibraryDB(a, book)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []LibraryNote{}, nil
	}
	return queryNotes(db, ids, "", "")
}

func noteIDs(ids []string) ([]byte, error) {
	if len(ids) > 20 {
		return nil, errors.New("每次对话最多引用 20 张素材卡")
	}
	seen := make(map[string]bool)
	for _, id := range ids {
		if strings.TrimSpace(id) == "" || len(id) > 512 || seen[id] {
			return nil, errors.New("素材卡编号无效或重复")
		}
		seen[id] = true
	}
	return json.Marshal(ids)
}

type NoteRef struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Blocked bool     `json:"blocked"`
	Allowed []string `json:"allowed,omitempty"`
}

// 只返回本地可读的卡片标题和授权匹配结果。预览和发送仍由 LibraryContext 核验完整授权。
func (a *Library) CheckNoteRefs(book, providerID string, ids []string) ([]NoteRef, error) {
	db, err := LibraryDB(a, book)
	if err != nil {
		return nil, err
	}
	data, err := noteIDs(ids)
	if err != nil {
		return nil, err
	}
	providers, err := a.Models.ListProviders()
	if err != nil {
		return nil, err
	}
	offline := a.Store.Offline()
	byDestination := make(map[string][]string)
	valid := providerID == ""
	for _, p := range providers {
		if !p.Enabled || (offline && p.Channel != "local") || p.Valid() != nil {
			continue
		}
		dest := p.URL + " · " + p.Model
		byDestination[dest] = append(byDestination[dest], p.ID)
		valid = valid || p.ID == providerID
	}
	if !valid {
		return nil, errors.New("请选择可用的模型")
	}
	rows, err := db.Query(`SELECT n.id,n.title,
		min(coalesce(json_extract(g.rights,'$.destination'),'')),
		max(coalesce(json_extract(g.rights,'$.destination'),''))
		FROM json_each(?) picked JOIN notes n ON n.id=picked.value
		JOIN note_sources s ON n.id=s.note_id LEFT JOIN grants g ON s.source_id=g.source_id
		GROUP BY n.id HAVING count(*)=count(*) FILTER (WHERE `+LocalRights+`)
		ORDER BY picked.key`, string(data), LibraryToday())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	refs := []NoteRef{}
	for rows.Next() {
		var ref NoteRef
		var first, last string
		if err := rows.Scan(&ref.ID, &ref.Title, &first, &last); err != nil {
			return nil, err
		}
		if first == last && first != "" {
			ref.Allowed = byDestination[first]
		}
		ref.Blocked = providerID != "" && !slices.Contains(ref.Allowed, providerID)
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}

func queryNotes(db *sql.DB, ids []string, dest, q string) ([]LibraryNote, error) {
	join, order := "", "n.rowid DESC"
	args := []any{}
	if ids != nil {
		data, err := noteIDs(ids)
		if err != nil {
			return nil, err
		}
		join, order = " JOIN json_each(?) picked ON picked.value=n.id", "picked.key"
		args = append(args, string(data))
	}
	rows, err := db.Query(`SELECT n.id,n.title,n.body,n.evidence,group_concat(g.revision,',' ORDER BY s.source_id) FROM notes n`+join+`
 JOIN note_sources s ON n.id=s.note_id LEFT JOIN grants g ON s.source_id=g.source_id
 GROUP BY n.id HAVING count(*)=sum(CASE WHEN `+LocalRights+` AND (?='' OR json_extract(g.rights,'$.destination')=?) THEN 1 ELSE 0 END)
 ORDER BY `+order, append(args, LibraryToday(), dest, dest)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	terms := strings.Fields(searchKey(q))
	notes := []LibraryNote{}
	for rows.Next() {
		var n LibraryNote
		if err = rows.Scan(&n.ID, &n.Title, &n.Body, &n.Evidence, &n.Revision); err != nil {
			return nil, err
		}
		if matchesTerms(terms, n.Title, n.Body, n.Evidence) {
			notes = append(notes, n)
		}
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
	notes, err := queryNotes(db, ids, dest, "")
	if err != nil || len(notes) != len(ids) {
		return "", errGrant
	}
	data, err := json.Marshal(notes)
	return string(data), err
}
