package memory

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"heartpen-ai/internal/store"
)

func ContextScope(story, facts string, data map[string]string) string {
	// 0.20.0 之前没有规划字段，记忆任务复核旧候选时仍核对原设定和事实。
	if data != nil {
		facts += strings.Join([]string{data["总纲"], data["卷纲"], data["章纲"], data["场景规划"], data["上一章结尾"]}, "\x00")
		if recent := data["前两章章纲结尾"]; recent != "" {
			facts += "\x00" + recent
		}
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(story+"\x00"+facts)))
}

func SnapshotText(tx store.StoryReader, c, who string, includeCurrent bool, entries []store.StoryEntry) (string, error) {
	var text strings.Builder
	order, err := store.StoryOrder(tx)
	if err != nil {
		return "", err
	}
	names := map[string]string{}
	for _, e := range entries {
		if e.Status == "已确认" && !e.Stale && e.Kind != "地图" {
			names[e.ID] = e.Name
		}
	}
	if issues := affiliationIssues(entries, names); len(issues) > 0 {
		return "", errors.New(issues[0].Reason + "，请先在智能记忆中核对归属")
	}
	for _, e := range entries {
		if names[e.ID] == "" || e.Kind == "事实" && e.From != c {
			continue
		}
		if e.Left != "" && (names[e.Left] == "" || names[e.Right] == "") {
			continue
		}
		info := e.Detail
		for _, person := range e.People {
			if name := names[person]; name != "" {
				info += " 参与人：" + name
			}
		}
		if who == "作者" && e.Kind == "伏笔" && e.Due != "" && (e.Phase == "埋设" || e.Phase == "推进") {
			info += fmt.Sprintf(" 计划第%d章回收", order[e.Due])
			if order[e.Due] < order[c] {
				info += "（已逾期）"
			} else if e.Due == c {
				info += "（本章到期）"
			}
		}
		if e.Kind == "路线" && e.Minutes > 0 {
			info += fmt.Sprintf(" 单程%d分钟", e.Minutes)
		}
		if e.Except != "" {
			info += " 例外条件：" + e.Except
		}
		fmt.Fprintf(&text, "%s：%s %s %s %s %s %s\n", e.Kind, names[e.Left], e.Name, names[e.Right], e.Alias, info, e.Phase)
	}
	rows, err := tx.Query(`SELECT m.body,m.locked FROM summaries m JOIN sections s ON s.id=m.chapter JOIN story_finals f ON f.chapter=m.chapter AND f.revision=m.revision
 WHERE m.stale=0 AND f.stale=0 AND m.observer=? AND s.sort_key<=(SELECT sort_key FROM sections WHERE id=?) AND (? OR s.id<>?) ORDER BY m.locked DESC,s.sort_key DESC`, who, c, includeCurrent, c)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	recent := 0
	for rows.Next() {
		var body string
		var locked bool
		if err = rows.Scan(&body, &locked); err != nil {
			return "", err
		}
		if locked {
			fmt.Fprintf(&text, "锁定摘要：%s\n", strings.ReplaceAll(body, "\n", "\n锁定摘要："))
		} else if body != "" {
			fmt.Fprintf(&text, "前情：%s\n", body)
			recent++
			if recent == 5 {
				break
			}
		}
	}
	return text.String(), rows.Err()
}
