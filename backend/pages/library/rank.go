package library

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// 词群仅补充常见近义表达。每次查询即时构建稀疏向量，不持久化外部资料或衍生索引。
const relatedTerms = `
初见 相遇 邂逅 初识 相识
重逢 再会 重聚 团聚 相见
离别 告别 道别 送别 辞行 分别
争吵 吵架 口角 争执 争辩
和解 冰释前嫌 言和 和好
背叛 辜负 叛变 出卖 叛逃
跟踪 追踪 尾随 跟随 跟梢
偷听 窃听 监听
线索 证据 蛛丝马迹 端倪 迹象
隐瞒 隐藏 隐匿 保密 遮掩
公开 揭露 曝光 揭晓 真相
识破 看穿 拆穿 败露 戳穿
身世 身份 来历 出身
伪装 假扮 假冒 乔装 易容
绑架 劫持 挟持 绑票
救出 解救 营救 援救 救援
偷袭 突袭 埋伏 伏击 夜袭
战争 交战 开战 打仗 激战 交锋
战败 溃败 败北 失利
获胜 得胜 胜利 夺冠
撤退 撤离 退兵 撤军
结盟 联盟 联手 同盟 合作
和谈 谈判 议和 停战 求和
复仇 报仇 雪恨
越狱 逃狱 脱狱
牢房 监狱 牢狱 牢笼
逃跑 逃亡 逃离 逃走 出逃 逃脱
追杀 追捕 追击 通缉
入侵 进犯 侵略
守卫 守护 保护 防守 防御
仇敌 敌人 对手 敌军
伙伴 同伴 队友 同行
家人 亲人 亲属 家属
家族 族人 宗族
母亲 妈妈 娘亲
父亲 爸爸 爹爹
伴侣 爱人 恋人 情侣
修行 修炼 练功 修习
受伤 负伤 重伤
治病 医治 救治 疗伤 治疗 包扎
大夫 医生 郎中 医师
中毒 毒发 毒药 下毒
去世 逝世 身亡 死亡 病逝 丧生
婚礼 结婚 成婚 成亲 婚宴 嫁娶
葬礼 丧礼 葬仪 出殡 下葬
庆典 庆祝 祝贺 庆贺
承诺 诺言 许诺 保证
立誓 发誓 宣誓 誓言
偷窃 盗窃 偷走 失窃 行窃
财宝 宝藏 珍宝 宝物
信件 书信 信函 书函
诡计 计谋 谋略 策略 计策
失忆 遗忘 忘记
回忆 回想 想起 追忆
故乡 家乡 故土 老家
噩梦 恶梦 梦魇
恐惧 害怕 畏惧 惊恐 惊慌 恐慌
喜悦 快乐 开心 高兴 欣喜 欢喜
愤怒 气愤 发火 恼怒 生气 怒火
悲伤 伤心 悲哀 难过 痛苦
绝望 心灰意冷 灰心
惊讶 震惊 诧异 吃惊
焦虑 不安 担忧 担心 忧虑
孤独 寂寞 孤单
山洞 洞穴 岩洞 石洞
密室 暗室 密屋 暗房
隧道 密道 地道 通道 暗道
山林 森林 树林 丛林
河流 江河 河水 江水
城镇 小镇 镇子
客栈 旅馆 酒馆 旅店
码头 渡口 港口
船只 小船 船舶 舟船
失火 起火 火灾 着火
洪水 山洪 洪灾 水灾
暴雨 大雨 暴风雨 雷雨
暴雪 大雪 风雪
浓雾 大雾 迷雾 雾气
黎明 清晨 破晓 天亮 晨曦
中午 正午 午间
黄昏 傍晚 日落 暮色 夕阳
深夜 半夜 午夜 夜半
出发 启程 动身 出行
归来 回归 返回 归队
冲突 矛盾 对峙 对抗
出场 登场 现身 入场 亮相
节奏 快慢 缓急 张弛
视角 视点 叙述者
伏笔 铺垫 暗示 悬念
转折 反转 逆转
对话 对白 交谈 谈话
`

func noteVector(text string) map[string]float64 {
	text = strings.ToLower(text)
	v := make(map[string]float64)
	var prev rune
	for _, c := range text {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) {
			prev = 0
			continue
		}
		v[string(c)] += 0.35
		if prev != 0 {
			v[string([]rune{prev, c})]++
		}
		prev = c
	}
	for _, group := range termGroups {
		for _, word := range group {
			if strings.Contains(text, word) {
				v["#"+group[0]] = 1.6
				break
			}
		}
	}
	return v
}

var termGroups = func() [][]string {
	var groups [][]string
	for _, line := range strings.Split(strings.TrimSpace(relatedTerms), "\n") {
		groups = append(groups, strings.Fields(line))
	}
	return groups
}()

func WordScores(refs, lines []string) [][]float64 {
	unit := func(text string) map[string]float64 {
		v := noteVector(text)
		sum := 0.0
		for _, x := range v {
			sum += x * x
		}
		for k := range v {
			v[k] /= math.Sqrt(sum)
		}
		return v
	}
	parts := make([]map[string]float64, len(lines))
	for i, s := range lines {
		parts[i] = unit(s)
	}
	rows := make([][]float64, len(refs))
	for i, s := range refs {
		v := unit(s)
		rows[i] = make([]float64, len(lines))
		for j, part := range parts {
			for k, x := range v {
				rows[i][j] += x * part[k]
			}
		}
	}
	return rows
}

func RankNotes(notes []LibraryNote, q string) []LibraryNote {
	q = strings.ToLower(q)
	query := noteVector(q)
	type candidate struct {
		note   LibraryNote
		vector map[string]float64
		score  float64
	}
	var matches []candidate
	df := make(map[string]int)
	for _, n := range notes {
		text := n.Title + " " + n.Body + " " + n.Evidence
		vector := noteVector(text)
		hit := false
		for k := range vector {
			df[k]++
			if query[k] != 0 && len([]rune(k)) >= 2 {
				hit = true
			}
		}
		exact := strings.Contains(strings.ToLower(text), q)
		if !hit && !exact {
			continue
		}
		score := 0.
		if exact {
			score = 1
		}
		matches = append(matches, candidate{n, vector, score})
	}
	// 以授权卡片集统计逆文档频率，再按余弦相似度稳定排序，保留原文直达命中。
	norm := func(v map[string]float64) float64 {
		sum := 0.
		for k, tf := range v {
			weight := math.Log1p(tf) * (1 + math.Log(float64(1+len(notes))/float64(1+df[k])))
			v[k] = weight
			sum += weight * weight
		}
		return math.Sqrt(sum)
	}
	qnorm := norm(query)
	for i, m := range matches {
		denom := qnorm * norm(m.vector)
		if denom > 0 {
			for k, x := range query {
				matches[i].score += x * m.vector[k] / denom
			}
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	ranked := make([]LibraryNote, 0, len(matches))
	for _, m := range matches {
		ranked = append(ranked, m.note)
	}
	return ranked
}

func (a *Library) RankNotes(book, q string) ([]LibraryNote, error) {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 512 {
		return a.SearchNotes(book, q)
	}
	notes, err := a.SearchNotes(book, "")
	if err != nil {
		return nil, err
	}
	return a.validNotes(book, RankNotes(notes, q))
}

func (a *Library) validNotes(book string, ranked []LibraryNote) ([]LibraryNote, error) {
	fresh, err := a.SearchNotes(book, "")
	if err != nil {
		return nil, err
	}
	valid := make(map[string]string, len(fresh))
	for _, n := range fresh {
		valid[n.ID] = n.Revision
	}
	result := ranked[:0]
	for _, n := range ranked {
		if r, ok := valid[n.ID]; ok && r == n.Revision {
			result = append(result, n)
		}
	}
	return result, nil
}
