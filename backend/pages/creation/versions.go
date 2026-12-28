package creation

import (
	"database/sql"
	"encoding/json"
	"errors"

	"heartpen-ai/internal/store"
)

func (a *Creation) CreateRevision(id, cid string, base int, blocks []store.Block, op string) (Chapter, error) {
	return SaveChapter(a, id, cid, base, blocks, op, "手动保存")
}

func (a *Creation) ListRevisions(id, cid string) ([]Revision, error) {
	db, e := a.Store.Project(id)
	if e != nil {
		return nil, e
	}
	rows, e := db.Query("SELECT id,source,created_at,version FROM revisions WHERE chapter_id=? ORDER BY version DESC", cid)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []Revision{}
	for rows.Next() {
		var v Revision
		if e = rows.Scan(&v.ID, &v.Source, &v.Created, &v.Version); e != nil {
			return nil, e
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func (a *Creation) CompareRevisions(id, cid, revision string) (blocks []store.Block, e error) {
	db, e := a.Store.Project(id)
	if e != nil {
		return nil, e
	}
	return revisionBlocks(db, cid, revision)
}

func revisionBlocks(db rowReader, cid, revision string) (blocks []store.Block, e error) {
	var raw string
	if e = db.QueryRow("SELECT blocks_json FROM revisions WHERE id=? AND chapter_id=?", revision, cid).Scan(&raw); e == nil {
		blocks, e = store.DecodeBlocks(raw, nil)
	}
	return
}

// 已删段落按历史顺序插回相邻的存续段之间，现稿中的新段和未选段保持原序。
func restoreBlocks(current, old []store.Block, selected []int) ([]store.Block, error) {
	pick := make([]bool, len(old))
	for _, i := range selected {
		if i < 0 || i >= len(old) || pick[i] {
			return nil, errors.New("请选择有效且不重复的段落")
		}
		pick[i] = true
	}
	pos := make(map[string]int, len(current))
	for i, b := range current {
		pos[b.ID] = i
	}
	before := map[int][]store.Block{}
	var pending []store.Block
	prev := -1
	for i, b := range old {
		j, ok := pos[b.ID]
		if !ok {
			if pick[i] {
				pending = append(pending, b)
			}
			continue
		}
		if len(pending) > 0 {
			if prev >= j {
				return nil, errors.New("前后段落顺序已改变，请手动插入已删段落")
			}
			before[j] = pending
			pending = nil
		}
		if pick[i] {
			current[j] = b
		}
		prev = j
	}
	if len(pending) > 0 {
		if prev < 0 || before[prev+1] != nil {
			return nil, errors.New("找不到相邻段落，请手动插入或确认整章恢复")
		}
		before[prev+1] = pending
	}
	if len(before) == 0 {
		return current, nil
	}
	out := make([]store.Block, 0, len(current)+len(selected))
	for j, b := range current {
		out = append(out, before[j]...)
		out = append(out, b)
	}
	return append(out, before[len(current)]...), nil
}

func (a *Creation) RestoreRevision(id, cid string, base int, revision string, selected []int, op string) (ch Chapter, err error) {
	defer translateSaveError(&err)
	if op == "" || len(op) > 256 || len(selected) > 100000 {
		return ch, errors.New("恢复请求无效")
	}
	db, e := a.Store.Project(id)
	if e != nil {
		return ch, e
	}
	tx, e := store.BeginEdit(db)
	if e != nil {
		return ch, e
	}
	defer tx.Rollback()
	if len(selected) == 0 {
		selected = nil
	}
	request, _ := json.Marshal([]any{"版本恢复", cid, base, revision, selected})
	var previous, result string
	e = tx.QueryRow("SELECT request,result FROM story_receipts WHERE operation=?", op).Scan(&previous, &result)
	if e == nil {
		if previous != string(request) {
			return ch, errors.New("操作号重复使用")
		}
		err = json.Unmarshal([]byte(result), &ch)
		return ch, err
	}
	if e != sql.ErrNoRows {
		return ch, e
	}
	blocks, e := revisionBlocks(tx, cid, revision)
	if e != nil {
		return ch, e
	}
	if len(selected) > 0 {
		current, e := ChapterRow(tx, cid)
		if e != nil {
			return ch, e
		}
		blocks, e = restoreBlocks(current.Blocks, blocks, selected)
		if e != nil {
			return ch, e
		}
	}
	ch, e = SaveTx(tx, cid, base, blocks, op, "版本恢复")
	if e != nil {
		return Chapter{}, e
	}
	body, e := json.Marshal(ch)
	if e != nil {
		return Chapter{}, e
	}
	if _, e = tx.Exec("INSERT INTO story_receipts VALUES(?,?,?)", op, string(request), string(body)); e != nil {
		return Chapter{}, e
	}
	return ch, tx.Commit()
}
