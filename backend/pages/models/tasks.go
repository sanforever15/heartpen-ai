package models

import (
	"errors"
)

var AITasks = map[string]string{
	"大纲规划":  "为作者规划小说主线与后续章节。第一行写“总纲｜主线、冲突、转折与结局”，此后每行写“章名｜本章目标、阻碍与悬念”。使用全角竖线分隔，不写编号、表头或额外说明。",
	"前情摘要":  "仅依据本章正文提炼关键事件、转折、人物状态和未解伏笔。使用中文，保留不确定性，不补写情节，不输出分析过程。",
	"一致性检查": "逐项核对人物动机、认知、天气、技能条件与跨地点行程。每条给出原文短引、段号、冲突依据和建议。区分明确矛盾与待核实推测，证据不足时不要下结论。",
	"构思":    "回答作者的问题，所有建议均待确认。",
	"续写":    "只返回新增正文，每段一行，不重复已有段落。",
	"改写":    "仅改写选区，保持原段数与顺序，每段一行，只返回正文。",
	"润色":    "仅润色选区，保留事实、段数与顺序，每段一行，只返回正文。",
	"剧情推演":  "提出三个不同分支，每个分支说明代价和后果，每个分支一行。",
}

func (a *Models) SetTaskModel(task, id string) error {
	a.Jobs.Lock()
	defer a.Jobs.Unlock()
	if e := InitModels(a); e != nil {
		return e
	}
	if AITasks[task] == "" {
		return errors.New("任务无效")
	}
	if id != "" {
		if p, e := LookupProvider(a, id); e != nil || !p.Enabled {
			return errors.New("通道不可用")
		}
	}
	_, e := a.Store.DB.Exec("INSERT OR REPLACE INTO model_task VALUES(?,?)", task, id)
	clear(a.Jobs.Previews)
	return e
}

func (a *Models) TaskModels() (map[string]string, error) {
	if e := InitModels(a); e != nil {
		return nil, e
	}
	rows, e := a.Store.DB.Query("SELECT task,provider FROM model_task")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	result := map[string]string{}
	for rows.Next() {
		var task, id string
		if e = rows.Scan(&task, &id); e != nil {
			return nil, e
		}
		result[task] = id
	}
	return result, rows.Err()
}
