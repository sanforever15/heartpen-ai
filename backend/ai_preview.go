package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (a *App) prompt(q AIRequest, p Provider) (string, error) {
	return a.compose(q, p, &AIPreview{})
}
func lastParagraph(blocks []Block) string {
	for i := len(blocks) - 1; i >= 0; i-- {
		if text := strings.TrimSpace(blocks[i].Text); text != "" {
			return text
		}
	}
	return ""
}

func (a *App) compose(q AIRequest, p Provider, info *AIPreview) (string, error) {
	db, err := a.project(q.ProjectID)
	if err != nil {
		return "", err
	}
	var active bool
	if err = db.QueryRow("SELECT status='在写' FROM project_meta").Scan(&active); err != nil {
		return "", err
	}
	if !active {
		return "", errors.New("请先还原作品再使用 AI 创作")
	}
	if p.Channel == "codex" && q.Limit < 16 {
		return "", errors.New("Codex 输出上限至少为 16 tokens")
	}
	if aiTasks[q.Task] == "" || q.Limit < 1 || q.Limit > 16384 || len(q.Text) > 64000 || len(q.Thread) > 100 || len(q.Refs) > 24 || q.Task == "构思" && strings.TrimSpace(q.Text) == "" {
		return "", errors.New("INVALID_INPUT 请检查任务、指令和输出上限")
	}
	if q.Observer != "作者" && (q.Selection != nil || len(q.Refs) > 0 || q.Task != "构思" && q.Task != "剧情推演") {
		return "", errors.New("SCOPE_DENIED 非作者视角只允许在可见设定内构思或推演")
	}
	c, e := a.readChapter(q.ProjectID, q.ChapterID)
	if e != nil {
		return "", e
	}
	if c.Version != q.Version {
		return "", errors.New("REV_CONFLICT 章节已变化，请重新预览")
	}
	data := map[string]string{}
	if q.Selection != nil {
		if _, _, _, _, e = q.Selection.locate(c.Blocks); e != nil {
			return "", e
		}
		data["选区"] = q.Selection.Text
	} else if q.Task == "润色" || q.Task == "改写" {
		return "", errors.New("请在写作台选择需要修改的内容")
	}
	if q.Task == "续写" && q.Selection == nil {
		data["章末"] = lastParagraph(c.Blocks)
	}
	memory := q.Task == "前情摘要" || q.Task == "一致性检查"
	if q.Observer == "作者" && !memory && !q.SkipPlan {
		if c.Outline != "" {
			data["章纲"] = c.Outline
		}
		if ok, err := hasPlans(db); err != nil {
			return "", err
		} else if ok {
			keys := map[string]string{"总纲": "总纲", "卷/" + c.Volume: "卷纲", "场景/" + c.ID: "场景规划"}
			rows, err := db.Query("SELECT scope,body FROM writing_plans WHERE scope IN ('总纲',?,?)", "卷/"+c.Volume, "场景/"+c.ID)
			if err != nil {
				return "", err
			}
			for rows.Next() {
				var key, body string
				if err = rows.Scan(&key, &body); err != nil {
					rows.Close()
					return "", err
				}
				data[keys[key]] = body
			}
			if err = rows.Err(); err != nil {
				return "", err
			}
		}
		if q.Task == "续写" && q.Selection == nil && data["章末"] == "" {
			var raw string
			err = db.QueryRow(`SELECT r.blocks_json FROM sections s JOIN story_finals f ON s.id=f.chapter AND f.stale=0
				JOIN revisions r ON r.id=f.revision AND r.chapter_id=s.id
				WHERE s.sort_key=(SELECT sort_key-1 FROM sections WHERE id=?)`, c.ID).Scan(&raw)
			if err != nil && err != sql.ErrNoRows {
				return "", err
			}
			if err == nil {
				blocks, err := decodeBlocks(raw, nil)
				if err != nil {
					return "", err
				}
				if end := []rune(lastParagraph(blocks)); len(end) > 0 {
					data["上一章结尾"] = string(end[max(0, len(end)-500):])
				}
			}
		}
	}
	if memory {
		if q.Selection != nil || len(q.Refs) > 0 {
			return "", errors.New("SCOPE_DENIED 智能记忆任务不接受选区或素材卡")
		}
		var body strings.Builder
		for i, b := range c.Blocks {
			fmt.Fprintf(&body, "第%d段 %s\n", i+1, b.Text)
		}
		data["本章全文"] = body.String()
	}
	if q.Recall != "" && (q.Observer != "作者" || memory || len([]rune(q.Recall)) > 64 || strings.TrimSpace(q.Recall) == "") {
		return "", errors.New("SCOPE_DENIED 仅作者可在写作时指定 1 至 64 字的原文检索词")
	}
	story, entries, e := a.contextSnapshot(q.ProjectID, q.ChapterID, q.Observer, !memory, q.Recall)
	if e != nil {
		return "", e
	}
	if len(q.Refs) > 0 {
		refs, e := libraryContext(db, q.Refs, p.URL+" · "+p.Model)
		if e != nil {
			return "", e
		}
		data["参考资料"] = refs
	}
	return a.fitContext(q, p, info, data, story, entries)
}
func (a *App) PreviewContext(q AIRequest) (AIPreview, error) {
	a.models.Lock()
	defer a.models.Unlock()
	var v AIPreview
	p, e := a.provider(q.ProviderID)
	if e != nil {
		return v, e
	}
	if _, e = a.aiKey(p); e != nil {
		return v, e
	}
	prompt, e := a.compose(q, p, &v)
	if e != nil {
		return v, e
	}
	if q.Thread == "" {
		q.Thread = newID()
	}
	for id, prev := range a.models.previews {
		if time.Now().After(prev.expires) {
			delete(a.models.previews, id)
		}
	}
	if len(a.models.previews) >= 64 {
		clear(a.models.previews)
	}
	// ponytail: 暂按字节保守预留，厂商支持预先计数后改用实际输入用量。
	in := len(prompt) + 64
	v.ID, v.Token, v.Request, v.Prompt = newID(), newID(), q, prompt
	v.Destination, v.Input, v.Cost, v.Currency = p.URL+" · "+p.Model, in, p.price(in, q.Limit), p.Currency
	v.expires = time.Now().Add(5 * time.Minute)
	a.models.previews[v.ID] = v
	return v, nil
}
