package ai

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"heartpen-ai/internal/store"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/models"
)

func Prompt(a *AI, q models.AIRequest, p models.Provider) (string, error) {
	return a.compose(q, p, &models.AIPreview{})
}

func lastParagraph(blocks []store.Block) string {
	for i := len(blocks) - 1; i >= 0; i-- {
		if text := strings.TrimSpace(blocks[i].Text); models.HasVisibleText(text) {
			return text
		}
	}
	return ""
}

func (a *AI) compose(q models.AIRequest, p models.Provider, info *models.AIPreview) (string, error) {
	db, err := a.Store.Project(q.ProjectID)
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
	const instructionLimit = 64000
	if len(q.Text) > instructionLimit {
		return "", fmt.Errorf("INVALID_INPUT 指令上限为 %d 字节，超出 %d 字节，请精简后重试。", instructionLimit, len(q.Text)-instructionLimit)
	}
	if models.AITasks[q.Task] == "" || q.Limit < 1 || q.Limit > 16384 || len(q.Thread) > 100 || len(q.Refs) > 24 || q.Task == "构思" && strings.TrimSpace(q.Text) == "" {
		return "", errors.New("INVALID_INPUT 请检查任务、指令和输出上限")
	}
	if q.Observer != "作者" && (q.Selection != nil || len(q.Refs) > 0 || q.Task != "构思" && q.Task != "剧情推演") {
		return "", errors.New("SCOPE_DENIED 非作者视角只允许在可见设定内构思或推演")
	}
	c, e := creation.LoadChapter(a.Creation, q.ProjectID, q.ChapterID)
	if e != nil {
		return "", e
	}
	if c.Version != q.Version {
		return "", errors.New("REV_CONFLICT 章节已变化，请重新预览")
	}
	data := map[string]string{}
	if (q.Task == "润色" || q.Task == "改写") && (q.Selection == nil || !models.HasVisibleText(q.Selection.Text)) {
		return "", errors.New("请在写作台选中需要修改的正文，不能只选空白")
	}
	if q.Selection != nil {
		if _, _, _, _, e = q.Selection.Locate(c.Blocks); e != nil {
			return "", e
		}
		data["选区"] = q.Selection.Text
	}
	memory := q.Task == "前情摘要" || q.Task == "一致性检查"
	if memory {
		if q.Selection != nil || len(q.Refs) > 0 {
			return "", errors.New("SCOPE_DENIED 智能记忆任务不接受选区或素材卡")
		}
		var body strings.Builder
		for i, b := range c.Blocks {
			fmt.Fprintf(&body, "第%d段 %s\n", i+1, b.Text)
		}
		data["本章全文"] = body.String()
	} else if err := addPlans(db, q, c, data); err != nil {
		return "", err
	}
	if q.Recall != "" && (q.Observer != "作者" || memory || len([]rune(q.Recall)) > 64 || strings.TrimSpace(q.Recall) == "") {
		return "", errors.New("SCOPE_DENIED 仅作者可在写作时指定 1 至 64 字的原文检索词")
	}
	story, entries, e := a.contextSnapshot(q.ProjectID, q.ChapterID, q.Observer, !memory, q.Recall)
	if e != nil {
		return "", e
	}
	if len(q.Refs) > 0 {
		refs, e := library.LibraryContext(db, q.Refs, p.URL+" · "+p.Model)
		if e != nil {
			return "", e
		}
		data["参考资料"] = refs
	}
	return a.fitContext(q, p, info, data, story, entries)
}

func addPlans(db store.StoryReader, q models.AIRequest, c creation.Chapter, data map[string]string) error {
	if q.Task == "续写" && q.Selection == nil {
		data["章末"] = lastParagraph(c.Blocks)
	}
	if q.Observer == "作者" && !q.SkipPlan {
		if c.Outline != "" {
			data["章纲"] = c.Outline
		}
		if q.Task == "大纲规划" {
			var recent string
			err := db.QueryRow(`SELECT coalesce(group_concat(substr(title,1,48)||'｜'||substr(outline,-120),char(10) ORDER BY sort_key),'')
			 FROM (SELECT title,outline,sort_key FROM sections WHERE sort_key<(SELECT sort_key FROM sections WHERE id=?)
			 ORDER BY sort_key DESC LIMIT 2) WHERE trim(outline)!=''`, c.ID).Scan(&recent)
			if err != nil {
				return err
			}
			if recent != "" {
				data["前两章章纲结尾"] = recent
			}
		}
		if ok, err := creation.HasPlans(db); err != nil {
			return err
		} else if ok {
			// 按完整层级匹配，避免“第一卷”串入“第一卷外”。
			rows, err := db.Query(`SELECT scope,body FROM writing_plans
			 WHERE scope IN ('总纲',?1,?2) OR instr(?1,scope||'/')=1
			 ORDER BY length(scope)`, "卷/"+c.Volume, "场景/"+c.ID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var key, body string
				if err = rows.Scan(&key, &body); err != nil {
					rows.Close()
					return err
				}
				switch key {
				case "总纲":
					data["总纲"] = body
				case "场景/" + c.ID:
					data["场景规划"] = body
				default:
					if data["卷纲"] != "" {
						data["卷纲"] += "\n"
					}
					data["卷纲"] += "【" + strings.TrimPrefix(key, "卷/") + "】" + body
				}
			}
			if err = rows.Err(); err != nil {
				return err
			}
		}
		if q.Task == "续写" && q.Selection == nil && data["章末"] == "" {
			var raw string
			err := db.QueryRow(`SELECT r.blocks_json FROM sections s JOIN story_finals f ON s.id=f.chapter AND f.stale=0
				JOIN revisions r ON r.id=f.revision AND r.chapter_id=s.id
				WHERE s.sort_key=(SELECT sort_key-1 FROM sections WHERE id=?)`, c.ID).Scan(&raw)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if err == nil {
				blocks, err := store.DecodeBlocks(raw, nil)
				if err != nil {
					return err
				}
				if end := []rune(lastParagraph(blocks)); len(end) > 0 {
					data["上一章结尾"] = string(end[max(0, len(end)-500):])
				}
			}
		}
	}
	return nil
}

func (a *AI) PreviewAvailableHistory(q models.AIRequest) (models.AIPreview, error) {
	if !q.History || q.Thread == "" || len(q.Refs) > 0 || len(q.OnlyTurns) == 0 || len(q.OnlyTurns) > 6 || q.Task == "前情摘要" || q.Task == "一致性检查" {
		return models.AIPreview{}, errors.New("请先选择本会话的历史对话")
	}
	for i, id := range q.OnlyTurns {
		if len(id) != 32 || slices.Contains(q.OnlyTurns[:i], id) {
			return models.AIPreview{}, errors.New("历史对话编号无效或重复")
		}
	}
	v, err := a.PreviewContext(q)
	if !errors.Is(err, errHistoryChanged) {
		return v, err
	}
	// 只用核验通过的轮次重新生成预览，正式发送仍严格核验这份清单。
	q.History = len(v.HistoryIDs) > 0
	q.OnlyTurns = nil
	if q.History {
		q.OnlyTurns = v.HistoryIDs
	}
	recovered, err := a.PreviewContext(q)
	if err == nil {
		recovered.HistorySkips = v.HistorySkips
	}
	return recovered, err
}

func (a *AI) PreviewContext(q models.AIRequest) (models.AIPreview, error) {
	if q.Task == "大纲规划" && q.PlanCount == 0 {
		q.PlanCount = 3
	}
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	// 空列表表示没有引用历史，区别于未记录引用轮次的旧候选。
	v := models.AIPreview{HistoryIDs: []string{}}
	p, e := models.LookupProvider(a.Models, q.ProviderID)
	if e != nil {
		return v, e
	}
	if _, e = models.AIKey(a.Models, p); e != nil {
		return v, e
	}
	prompt, e := a.compose(q, p, &v)
	if e != nil {
		return v, e
	}
	if q.Thread == "" {
		q.Thread = store.NewID()
	}
	for id, prev := range a.Models.Jobs.Previews {
		if time.Now().After(prev.Expires) {
			delete(a.Models.Jobs.Previews, id)
		}
	}
	if len(a.Models.Jobs.Previews) >= 64 {
		clear(a.Models.Jobs.Previews)
	}
	// ponytail: 暂按字节保守预留，厂商支持预先计数后改用实际输入用量。
	in := len(prompt) + 64
	v.ID, v.Token, v.Request, v.Prompt = store.NewID(), store.NewID(), q, prompt
	v.Destination, v.Input, v.Cost, v.Currency = p.URL+" · "+p.Model, in, p.Price(in, q.Limit), p.Currency
	v.Expires = time.Now().Add(5 * time.Minute)
	a.Models.Jobs.Previews[v.ID] = v
	return v, nil
}
