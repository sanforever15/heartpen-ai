package memory

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"heartpen-ai/internal/store"
)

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
