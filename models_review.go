package main

import (
	"encoding/json"
	"errors"
	"strings"
)

func candidateBlocks(r AIRun, c Chapter, selected []int) ([]Block, error) {
	q := r.Request
	bad := errors.New("候选稿或所选段落无效")
	if len(selected) == 0 || r.Status != "completed" || r.Applied != 0 || q.Task != "续写" && q.Task != "改写" && q.Task != "润色" {
		return nil, bad
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(r.Text, "\r\n", "\n")), "\n")
	keep := map[int]bool{}
	for _, n := range selected {
		if n < 0 || n >= len(lines) || keep[n] {
			return nil, bad
		}
		keep[n] = true
	}
	b := c.Blocks
	i, j, from, to := len(b)-1, len(b)-1, 0, 0
	if q.Selection != nil {
		var e error
		i, j, from, to, e = q.Selection.locate(b)
		// 只重定位同一段中唯一且未改变的原文。跨段和有歧义的修改仍须重新选取。
		s := q.Selection
		if e != nil && c.Version != q.Version && s.First == s.Last && s.Text != "" {
			for n, part := range b {
				if part.ID != s.First {
					continue
				}
				pos := strings.Index(part.Text, s.Text)
				if pos >= 0 && pos == strings.LastIndex(part.Text, s.Text) {
					i, j, from, to, e = n, n, pos, pos+len(s.Text), nil
				}
			}
		}
		if e != nil {
			return nil, e
		}
	} else if q.Task != "续写" {
		return nil, bad
	}
	var next []Block
	if q.Task == "续写" {
		idx := j + 1
		if q.Selection != nil && to < len(b[j].Text) {
			b = append(b[:j+1:j+1], append([]Block{{ID: newID(), Text: b[j].Text[to:]}}, b[j+1:]...)...)
			b[j].Text = b[j].Text[:to]
		}
		for n, line := range lines {
			if keep[n] {
				next = append(next, Block{ID: newID(), Text: line})
			}
		}
		return append(b[:idx:idx], append(next, b[idx:]...)...), nil
	}
	if len(lines) == j-i+1 {
		for n := range keep {
			text := lines[n]
			if n == 0 {
				text = b[i].Text[:from] + text
			}
			if n == j-i {
				text += b[j].Text[to:]
			}
			b[i+n].Text = text
		}
		return b, nil
	}
	if len(keep) != len(lines) {
		return nil, errors.New("候选与原文段数不同，请整组选取")
	}
	for n, line := range lines {
		id := newID()
		if n <= j-i {
			id = b[i+n].ID
		}
		next = append(next, Block{ID: id, Text: line})
	}
	next[0].Text = b[i].Text[:from] + next[0].Text
	next[len(next)-1].Text += b[j].Text[to:]
	return append(b[:i:i], append(next, b[j+1:]...)...), nil
}
func (a *App) ApplyChange(project, id string, base int, selected []int, op string) (Chapter, error) {
	return a.reviewChange(project, id, base, selected, op, false)
}
func (a *App) UndoChange(project, id, op string) (Chapter, error) {
	return a.reviewChange(project, id, 0, nil, op, true)
}
func (a *App) reviewChange(project, id string, base int, selected []int, op string, undo bool) (c Chapter, e error) {
	db, e := a.runDB(project)
	if e != nil {
		return
	}
	tx, e := db.Begin()
	if e != nil {
		return
	}
	defer tx.Rollback()
	var raw, before, applied, undone string
	var r AIRun
	if e = tx.QueryRow(`SELECT data,coalesce(before_json,''),coalesce(apply_op,''),coalesce(undo_op,'') FROM ai_runs WHERE id=?`, id).Scan(&raw, &before, &applied, &undone); e != nil {
		return
	}
	if e = json.Unmarshal([]byte(raw), &r); e != nil {
		return
	}
	if op == "" || r.Status != "completed" || r.Request.ProjectID != project {
		return c, errors.New("无法处理此候选稿")
	}
	c, e = chapterRow(tx, r.Request.ChapterID)
	if e != nil {
		return
	}
	if undo && undone == op || !undo && applied == op {
		return c, nil
	}
	source := "AI 采纳 · " + r.Request.Task
	var blocks []Block
	if undo {
		if r.Applied == 0 || r.Undone || c.Version != r.Applied {
			return c, errors.New("REV_CONFLICT 已有后续编辑，请到版本历史对比恢复")
		}
		if e = json.Unmarshal([]byte(before), &blocks); e != nil {
			return
		}
		base = c.Version
		source = "撤销 AI 采纳"
		undone = op
		r.Undone = true
	} else {
		if base != c.Version {
			return c, errors.New("REV_CONFLICT 章节已更新，请重新对比")
		}
		// 正文与章纲都可能随作品导出，须在同一事务中核验每张卡的全部来源。
		for _, ref := range r.Request.Refs {
			var allowed bool
			e = tx.QueryRow(`SELECT count(*)>0 AND count(*)=sum(CASE WHEN `+localRights+`
 AND json_extract(g.rights,'$.destination')=? AND json_extract(g.rights,'$.export')=1 THEN 1 ELSE 0 END)
 FROM notes n JOIN note_sources s ON n.id=s.note_id LEFT JOIN grants g ON g.source_id=s.source_id
 WHERE n.id=?`, libraryToday(), r.Destination, ref).Scan(&allowed)
			if e != nil {
				return
			}
			if !allowed || r.Destination == "" {
				return c, errors.New("SCOPE_DENIED 素材授权已失效或不允许导出，无法采纳到正文或章纲")
			}
		}
		if r.Request.Task == "剧情推演" {
			lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(r.Text, "\r\n", "\n")), "\n")
			if applied != "" || len(selected) != 1 || selected[0] < 0 || selected[0] >= len(lines) || strings.TrimSpace(lines[selected[0]]) == "" {
				return c, errors.New("请选取一个尚未采纳的分支")
			}
			if c.Outline != "" {
				c.Outline += "\n"
			}
			c.Outline += "【待审推演】" + lines[selected[0]]
			if len(c.Outline) > 1000000 {
				return c, errors.New("章纲过长")
			}
			if e = tx.QueryRow("UPDATE sections SET outline=? WHERE id=? AND (SELECT status FROM project_meta)='在写' RETURNING id", c.Outline, c.ID).Scan(&c.ID); e != nil {
				return
			}
			if _, e = tx.Exec("UPDATE ai_runs SET apply_op=?,data=json_set(data,'$.inOutline',json('true')) WHERE id=?", op, id); e != nil {
				return
			}
			return c, tx.Commit()
		}
		b, _ := json.Marshal(c.Blocks)
		before = string(b)
		blocks, e = candidateBlocks(r, c, selected)
		if e != nil {
			return
		}
		applied = op
		r.Applied = base + 1
	}
	c, e = saveTx(tx, c.ID, base, blocks, op, source)
	if e != nil {
		return
	}
	data, _ := json.Marshal(r)
	if _, e = tx.Exec("UPDATE ai_runs SET data=?,before_json=?,apply_op=?,undo_op=? WHERE id=?", string(data), before, applied, undone, id); e != nil {
		return
	}
	return c, tx.Commit()
}
