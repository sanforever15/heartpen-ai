package memory

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"heartpen-ai/internal/store"
)

var limitLine = regexp.MustCompile(`(?m)^\s*行为底线[：:]([^\r\n]+)`)
var prohibition = regexp.MustCompile(`^(?:绝不|从不|不会|不可|不得|不能|禁止|不)(.+)$`)
var modifier = regexp.MustCompile(`^(?:\s|竟然|竟|却|还是|突然|当众|决定|开始|立刻|亲手|终于|偷偷|公然|居然|再次|随即|又|便|就)*`)

// ponytail: 只核对作者列出的动作和明确主语，代词、反讽与引语由作者判断。
func NarrativeIssues(entries []store.StoryEntry, order map[string]int, c string, blocks []store.Block) []StoryIssue {
	type moment struct {
		day            int
		entry, chapter string
		block          store.Block
	}
	latest := map[string]moment{}
	nodes := map[string]store.StoryEntry{}
	var issues []StoryIssue
	for _, e := range entries {
		if e.Stale || e.Status != "已确认" {
			continue
		}
		if e.Kind == "人物" || e.Kind == "技能" || e.Kind == "境界" || e.Kind == "事件" {
			nodes[e.ID] = e
		}
		if e.Kind == "事实" && e.From != c {
			key, day := storyDay(e.Name)
			old := latest[key]
			if day > 0 && (order[e.From] > order[old.chapter] || e.From == old.chapter && day > old.day) {
				latest[key] = moment{day: day, entry: e.ID, chapter: e.From}
			}
		}
		if e.Kind != "人物" {
			continue
		}
		for _, line := range limitLine.FindAllStringSubmatch(e.Detail, -1) {
			for _, v := range strings.FieldsFunc(line[1], func(r rune) bool { return strings.ContainsRune("、，,；;。", r) }) {
				m := prohibition.FindStringSubmatch(strings.TrimSpace(v))
				if m == nil {
					continue
				}
				action := strings.TrimSpace(m[1])
				if action == "" {
					continue
				}
				for _, b := range blocks {
					if !strings.Contains(b.Text, action) {
						continue
					}
					if violatesLimit(b.Text, e, action) {
						issues = append(issues, StoryIssue{Category: "人物行为", Entry: e.ID, Block: b.ID, Text: b.Text, Reason: fmt.Sprintf("%s的行为底线是“%s”，请核对本段动作或人物转变", e.Name, m[0])})
					}
				}
			}
		}
	}
	for _, b := range blocks {
		key, day := storyDay(b.Text)
		if day == 0 {
			continue
		}
		old := latest[key]
		if day < old.day {
			where := "前文"
			if old.chapter != "" {
				where = fmt.Sprintf("第 %d 章", order[old.chapter])
			}
			issue := StoryIssue{Category: "时间线", Entry: old.entry, Block: b.ID, Text: b.Text, Reason: fmt.Sprintf("%s时间倒退至第 %d 天，%s已到第 %d 天，请核实是否为倒叙", key, day, where, old.day)}
			if old.chapter == c {
				issue.Evidence = []store.StoryEvidence{{Chapter: c, Block: old.block.ID, Text: old.block.Text}}
			}
			issues = append(issues, issue)
		} else {
			latest[key] = moment{day: day, chapter: c, block: b}
		}
	}
	for _, e := range entries {
		if e.Kind != "关系" || e.Stale || e.Status != "已确认" {
			continue
		}
		left, right := nodes[e.Left], nodes[e.Right]
		switch e.Name {
		case "导致":
			// ponytail: 只比较明确单向关系的首次提及，倒叙和铺垫交由作者判断。
			if e.Both || left.Kind != "事件" || right.Kind != "事件" || left.Name == right.Name || left.Block != "" && left.From != c {
				continue
			}
			cause := slices.IndexFunc(blocks, func(b store.Block) bool { return strings.Contains(b.Text, left.Name) })
			effect := slices.IndexFunc(blocks, func(b store.Block) bool { return strings.Contains(b.Text, right.Name) })
			if effect < 0 || cause <= effect || e.Except != "" && strings.Contains(blocks[effect].Text, e.Except) {
				continue
			}
			b := blocks[effect]
			issues = append(issues, StoryIssue{Category: "事件因果", Entry: e.ID, Related: []string{e.Left, e.Right}, Block: b.ID, Text: b.Text,
				Reason:   fmt.Sprintf("按设定，“%s”导致“%s”，这里先提到结果，请核对是否有意倒叙。", left.Name, right.Name),
				Evidence: []store.StoryEvidence{{Chapter: c, Block: blocks[cause].ID, Text: blocks[cause].Text}}})
		case "习得":
			if left.Kind != "人物" || right.Kind != "技能" && right.Kind != "境界" || e.From == c || order[e.From] == 0 {
				continue
			}
			for _, b := range blocks {
				if !strings.Contains(b.Text, right.Name) || e.Except != "" && strings.Contains(b.Text, e.Except) {
					continue
				}
				for _, verb := range []string{"首次学会", "第一次学会", "首次习得", "第一次习得", "首次掌握", "首次突破", "从未学过", "还不会", "尚未掌握"} {
					if violatesLimit(b.Text, left, verb+right.Name) {
						issues = append(issues, StoryIssue{Category: "人物成长", Entry: e.ID, Related: []string{e.Left, e.Right}, Block: b.ID, Text: b.Text,
							Reason: fmt.Sprintf("%s在第 %d 章已习得“%s”，请核对“%s%s”是否为回忆或能力变化。", left.Name, order[e.From], right.Name, verb, right.Name)})
						break
					}
				}
			}
		}
	}
	return issues
}

func violatesLimit(text string, e store.StoryEntry, action string) bool {
	for _, name := range strings.FieldsFunc(e.Name+"、"+e.Alias, func(r rune) bool { return strings.ContainsRune("、，,；;\n", r) }) {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		rest := text
		for {
			_, after, ok := strings.Cut(rest, name)
			if !ok {
				break
			}
			if strings.HasPrefix(after[len(modifier.FindString(after)):], action) {
				return true
			}
			rest = after
		}
	}
	return false
}

var skillAction = regexp.MustCompile("压制|克制|击败|胜过|战胜|压过")

var rainy = regexp.MustCompile("下雨|雨中|大雨|暴雨|雨天|雨夜|细雨|雨水|雨势|雨幕|落雨|雨点")
var sunny = regexp.MustCompile("晴|无雨|雨停|雨过天青|烈日|阳光明媚")
var noRain = regexp.MustCompile("(没有|没|不|未曾|未)下雨")

func Weather(text string) (rain, sun bool) {
	// 只替换否定短语，保留同段中后来发生的降雨。
	text = noRain.ReplaceAllString(text, "无雨")
	return rainy.MatchString(text), sunny.MatchString(text)
}

var explicitDay = regexp.MustCompile(`^(?:【([^【】\n]{1,32})】\s*)?第([0-9零一二两三四五六七八九十]+)[天日]`)

// ponytail: 多线叙事使用显式段首标记，未标注的倒叙由作者判断。
func storyDay(text string) (string, int) {
	if m := explicitDay.FindStringSubmatch(strings.TrimSpace(text)); m != nil {
		return m[1], durationNumber(m[2])
	}
	return "", 0
}

func reviewWeather(text, left, right, rule string) string {
	if !skillAction.MatchString(text) || strings.Contains(text, "无法") || strings.Contains(text, "不能") {
		return ""
	}
	rainRule, sunRule := Weather(rule)
	if rainRule == sunRule {
		return ""
	}
	a, b := strings.Index(text, left), strings.Index(text, right)
	if a < 0 || b < 0 {
		return ""
	}
	middle := text[min(a, b):max(a, b)]
	if !skillAction.MatchString(middle) {
		return ""
	}
	reversed := (a > b) != strings.Contains(middle, "被")
	isRain, isSun := Weather(text)
	setting := fmt.Sprintf("%s 克制 %s 的条件为“%s”", left, right, rule)
	switch {
	case isSun == isRain:
		return "天气未知或发生变化，请核实。" + setting
	case isSun && rainRule && !reversed:
		return "原文为晴天或无雨场景，请核实。" + setting
	case isRain && sunRule && !reversed:
		return "原文为雨天，请核实。" + setting
	case reversed && isRain == rainRule:
		return "原文克制方向与设定相反，请核实。" + setting
	}
	return ""
}

var journeyTime = regexp.MustCompile(`([0-9]+|[零一二两三四五六七八九十]+|半)\s*(个半|个)?\s*(刻钟|分钟|小时|时辰)`)

var journeyMethod = regexp.MustCompile("步行|徒步|骑马|骑车|乘船|坐船|驾车|乘车|飞行|御剑|传送")

func durationNumber(s string) int {
	if v, err := strconv.Atoi(s); err == nil && v <= 1000000 {
		return v
	}
	digits := map[string]int{"": 0, "零": 0, "一": 1, "二": 2, "两": 2, "三": 3, "四": 4, "五": 5, "六": 6, "七": 7, "八": 8, "九": 9}
	if a, b, ok := strings.Cut(s, "十"); ok {
		tens, ok1 := digits[a]
		ones, ok2 := digits[b]
		if !ok1 || !ok2 {
			return 0
		}
		return max(1, tens)*10 + ones
	}
	return digits[s]
}

func journeyMinutes(text string) (int, string) {
	minutes := 0
	var raw strings.Builder
	for _, m := range journeyTime.FindAllStringSubmatch(text, -1) {
		if raw.Len() != 0 && !strings.Contains(text, raw.String()+m[0]) {
			return 0, ""
		}
		unit := map[string]int{"刻钟": 15, "分钟": 1, "小时": 60, "时辰": 120}[m[3]]
		n := durationNumber(m[1])
		if n == 0 && m[1] != "半" {
			return 0, ""
		}
		minutes += n * unit
		if m[1] == "半" || m[2] == "个半" {
			minutes += unit / 2
		}
		raw.WriteString(m[0])
	}
	return minutes, raw.String()
}

// 只核对同一句中明确写出的途经点和时长。缺失路段、耗时或方式歧义交给作者判断。
func ReviewJourney(text string, names map[string]string, routes []store.StoryEntry) (StoryIssue, bool) {
	var issue StoryIssue
	actual, raw := journeyMinutes(text)
	if actual == 0 {
		return issue, false
	}
	positions := map[string]int{}
	var stops []string
	for _, r := range routes {
		for _, id := range []string{r.Left, r.Right} {
			if _, ok := positions[id]; ok {
				continue
			}
			positions[id] = strings.Index(text, names[id])
			if positions[id] >= 0 {
				stops = append(stops, id)
			}
		}
	}
	if len(stops) < 2 {
		return issue, false
	}
	slices.SortFunc(stops, func(a, b string) int { return positions[a] - positions[b] })
	mode := journeyMethod.FindString(text[:positions[stops[0]]])
	labels := []string{names[stops[0]]}
	var evidence []string
	total := 0
	for i, to := range stops[1:] {
		from := stops[i]
		if positions[from]+len(names[from]) > positions[to] {
			return issue, false
		}
		if next := journeyMethod.FindString(text[positions[from]+len(names[from]) : positions[to]]); next != "" {
			mode = next
		}
		var leg store.StoryEntry
		for _, r := range routes {
			if !(r.Left == from && r.Right == to || r.Both && r.Right == from && r.Left == to) {
				continue
			}
			if mode != "" && !strings.Contains(r.Name, mode) {
				continue
			}
			if r.Minutes == 0 || r.Except != "" && strings.Contains(text, r.Except) || leg.ID != "" {
				return issue, false
			}
			leg = r
		}
		if leg.ID == "" {
			return issue, false
		}
		evidence = append(evidence, leg.ID)
		labels = append(labels, fmt.Sprintf("—%s %d 分钟→ %s", leg.Name, leg.Minutes, names[to]))
		total += leg.Minutes
	}
	if strings.Contains(text, "往返") || strings.Contains(text, "来回") {
		labels = append(labels, "（按原路往返估算）")
		total *= 2
	}
	if actual >= total {
		return issue, false
	}
	issue.Entry, issue.Related = evidence[0], evidence[1:]
	issue.Reason = fmt.Sprintf("%s，合计 %d 分钟。原文为%s，请核实路线或交通方式。", strings.Join(labels, " "), total, raw)
	return issue, true
}
