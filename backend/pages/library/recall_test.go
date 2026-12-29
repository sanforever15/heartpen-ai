package library_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
)

// 作者常用短查询与预期证据，一行一章。相近的题材、动作和人物用作干扰项。
var recallCases = [][2]string{
	{"重逢", "阔别十年的师徒在茶馆再次相见。"},
	{"渡口告别", "阿姐站在渡口与故友道别，手帕被风吹入江中。"},
	{"母女争执", "母女俩为了那封信又吵了起来。"},
	{"误会解除", "亲耳听完当年的解释，他终于消除了误会。"},
	{"背叛同伴", "阿成出卖队友，将密令交给敌军。"},
	{"暗中跟踪", "屋檐下的黑衣人一路尾随，没发出半点声音。"},
	{"发现线索", "验尸官从袖口的泥点找到了新的蛛丝马迹。"},
	{"隐藏身份", "为隐瞒身世，她只肯用一个假名字。"},
	{"身份揭晓", "面具摘下，众人终于得知少年的真实身份。"},
	{"绑架", "一伙匪徒劫持了镖师的孩子。"},
	{"营救人质", "队长冒死冲进仓库，救出了最后一名人质。"},
	{"山林伏击", "山林中的弓箭手正准备偷袭商旅。"},
	{"两军交战", "南北两军在天亮前开战。"},
	{"战败撤退", "守军溃败后从北门撤离。"},
	{"结盟", "两个部族决定联手对付共同的敌人。"},
	{"和谈", "双方使节在边境开始议和。"},
	{"家族复仇", "为了给族人报仇，他只身闯入皇城。"},
	{"越狱", "囚徒挖通地道，连夜逃出牢房。"},
	{"逃亡途中", "逃亡途中，众人的最后一匹马也倒下了。"},
	{"客栈失火", "客栈后院起火，掌柜忙着疏散住客。"},
	{"暴雨", "半夜忽然下起倾盆大雨，河水漫上了桥。"},
	{"洪水", "山洪冲断了出城的石桥。"},
	{"浓雾", "海岸笼罩在大雾里，灯塔也失去了踪影。"},
	{"雪夜", "雪夜里传来了故人的敲门声。"},
	{"黎明启程", "天亮时商队从西门出发。"},
	{"黄昏归来", "日落之际，渔船满载而归。"},
	{"山洞", "洞穴深处传来沉重的喘息。"},
	{"密室", "暗室的墙壁上刻着一行古字。"},
	{"地下通道", "井底的密道直通后山。"},
	{"渡口", "渡口只剩一条破旧的船。"},
	{"婚礼", "成亲那日，新娘悄悄换掉了酒杯。"},
	{"葬礼", "出殡的队伍绕过旧城，停在河边。"},
	{"病逝", "老人因病去世，留下一份遗嘱。"},
	{"中毒", "银针变黑，医师断定病人中了毒。"},
	{"疗伤", "郎中替他包扎伤口，叮嘱他静养。"},
	{"失忆", "醒来时他失去了全部记忆。"},
	{"噩梦", "她从恶梦中惊醒，额上满是冷汗。"},
	{"童年回忆", "她想起童年时外婆做的桂花糕。"},
	{"思乡", "他望着故乡的方向，思乡之情油然而生。"},
	{"恐惧", "看见脚印后，孩子害怕得浑身发抖。"},
	{"喜悦", "听完这个好消息，大家都很高兴。"},
	{"愤怒", "他气愤地推开桌案，拒绝再听。"},
	{"绝望", "所有出口都被封住，她陷入绝望。"},
	{"立誓", "他对着祖先的画像发誓，绝不再逃。"},
	{"偷窃", "钱包被人偷走，旅客赶紧报官。"},
	{"密信", "信使把密信藏进了靴子。"},
	{"计谋败露", "军师的计谋被敌方识破。"},
	{"最后通牒", "对方发来最后通牒，限三日交人。"},
	{"宝藏", "地图上的红点标明了宝藏的位置。"},
	{"师徒决裂", "多年的师徒关系终于破裂，两人分道扬镳。"},
}

func TestLibraryRecall(t *testing.T) {
	if len(recallCases) != 50 {
		t.Fatal("评测集应含 50 条查询")
	}
	a, err := desktop.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer desktop.Close(a)
	p, err := a.CreateProject(creation.Project{Title: "召回评测", Mode: "长篇"})
	if err != nil {
		t.Fatal(err)
	}
	book := p.ID
	id, err := a.SaveBookmark(book, library.CatalogEntry{Title: "短篇集"})
	if err != nil {
		t.Fatal(err)
	}
	var body strings.Builder
	for i, tc := range recallCases {
		fmt.Fprintf(&body, "第%d章\n%s\n", i+1, tc[1])
	}
	body.WriteString("第五十一章\n第五十二章\n只是平淡的一天。")
	source, err := a.AttachSource(book, id, "评测稿", body.String(), library.SourceGrant{Holder: "本人", Basis: "自有", Local: true})
	if err != nil {
		t.Fatal(err)
	}
	job, err := a.StartAnalysis(book, source, -1, "节奏", false)
	if err != nil {
		t.Fatal(err)
	}
	var r library.AnalysisRun
	for range 500 {
		r, err = a.GetAnalysisRun(book, job)
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != "running" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if r.Status != "completed" || r.Total != 52 || r.Done != 52 || len(r.Results) != 52 || r.Results[50].Status != "failed" || !strings.Contains(r.Results[51].Evidence, "平淡") {
		t.Fatalf("分章结果异常 %+v", r)
	}
	if _, err = a.SaveChapterNote(book, job, 50, "空章"); err == nil {
		t.Fatal("失败章节不能保存")
	}
	if _, err = a.SaveChapterNote(book, job, 52, "越界"); err == nil {
		t.Fatal("拒绝越界章节")
	}
	if cards, err := a.SearchNotes(book, ""); err != nil || len(cards) != 0 {
		t.Fatal("批量分析不能自动入库")
	}
	batch := []library.ChapterNote{{Chapter: 0, Title: "笔记1"}, {Chapter: 50, Title: "空章"}}
	if _, err = a.SaveChapterNotes(book, job, batch); err == nil {
		t.Fatal("不应保存含失败章节的整批素材卡")
	}
	if cards, err := a.SearchNotes(book, ""); err != nil || len(cards) != 0 {
		t.Fatal("部分写入", cards, err)
	}
	batch[1] = library.ChapterNote{Chapter: 1, Title: "笔记2"}
	ids, err := a.SaveChapterNotes(book, job, batch)
	testutil.Must(t, err)
	again, err := a.SaveChapterNotes(book, job, batch)
	testutil.Must(t, err)
	if len(ids) != 2 || len(again) != 2 || ids[0] != again[0] || ids[1] != again[1] || ids[0] == ids[1] {
		t.Fatal(ids, again)
	}
	if _, err = a.SaveChapterNote(book, job, 0, "新标题"); err == nil {
		t.Fatal("重复提交覆盖旧标题")
	}
	for i, tc := range recallCases {
		if !strings.Contains(r.Results[i].Evidence, tc[1]) {
			t.Fatal("证据错章", i)
		}
		if _, err = a.SaveChapterNote(book, job, i, fmt.Sprintf("笔记%d", i+1)); err != nil {
			t.Fatal(err)
		}
	}
	if cards, err := a.SearchNotes(book, ""); err != nil || len(cards) != len(recallCases) {
		t.Fatal("逐章保存与批量保存生成了重复卡片", len(cards), err)
	}
	count := func(cards []library.LibraryNote, want string) int {
		for i, n := range cards[:min(len(cards), 5)] {
			if strings.Contains(n.Evidence, want) {
				return i + 1
			}
		}
		return 0
	}
	base, top1, top5 := 0, 0, 0
	for _, tc := range recallCases {
		cards, err := a.SearchNotes(book, tc[0])
		if err != nil {
			t.Fatal(err)
		}
		if count(cards, tc[1]) > 0 {
			base++
		}
		cards, err = a.RankNotes(book, tc[0])
		if err != nil {
			t.Fatal(err)
		}
		pos := count(cards, tc[1])
		if pos == 1 {
			top1++
		}
		if pos > 0 {
			top5++
		} else {
			t.Logf("前五未召回 %s", tc[0])
		}
	}
	t.Logf("50 项合成素材查询，无检索 0，关键词前五 %d，本地重排第一 %d，前五 %d", base, top1, top5)
	if top5 < 45 || top5 <= base {
		t.Fail()
	}
	if cards, err := a.RankNotes(book, "无关的火星飞碟"); err != nil || len(cards) > 0 {
		t.Fatal("无关结果", len(cards), err)
	}
	cancelled, err := a.StartAnalysis(book, source, -1, "节奏", true)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.CancelAnalysis(book, cancelled); err != nil {
		t.Fatal(err)
	}
	if state, err := a.GetAnalysisRun(book, cancelled); err != nil || state.Status != "cancelled" || len(state.Results) > 0 {
		t.Fatal("整书取消后不应接收结果", state.Status, err)
	}
	if _, err = a.SaveChapterNote(book, cancelled, 0, "已取消"); err == nil {
		t.Fatal("取消的批次不能保存")
	}
	job, err = a.StartAnalysis(book, source, -1, "节奏", true)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := a.GetCatalogEntry(book, id)
	if err != nil {
		t.Fatal(err)
	}
	if err = testutil.RevokeForTest(a, book, source, entry.Sources[0].Revision); err != nil {
		t.Fatal(err)
	}
	if _, err = a.GetAnalysisRun(book, job); err == nil {
		t.Fatal("撤权后不能读取整书结果")
	}
	if _, err = a.SaveChapterNote(book, job, 0, "已撤销"); err == nil {
		t.Fatal("撤销后禁止入库")
	}
	if cards, err := a.RankNotes(book, "重逢"); err != nil || len(cards) != 0 {
		t.Fatal("已撤销结果仍可见", err)
	}
}
