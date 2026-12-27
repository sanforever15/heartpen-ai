package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestCatalogOnline(t *testing.T) {
	if os.Getenv("HEARTPEN_TEST_CATALOG") != "1" {
		t.Skip("仅在启用公开书目测试后联网")
	}
	a, p, _ := storyFixture(t, 1)
	chinese, err := a.SearchCatalog(p, "红楼梦", true)
	must(t, err)
	found := false
	for _, entry := range chinese.Entries {
		if entry.Origin == "中文维基文库" && (entry.Title == "紅樓夢" || entry.Title == "红楼梦") {
			found = true
		}
	}
	if !found {
		t.Error("未获得中文书目", chinese.Warning)
	}
	r, e := a.SearchCatalog(p, "Jane Eyre", true)
	must(t, e)
	for _, b := range r.Entries {
		if b.Origin == "Open Library" && strings.Contains(b.Title, "Jane Eyre") {
			return
		}
	}
	t.Fatalf("未获得指定书目 %s", r.Warning)
}

func TestFactRecall(t *testing.T) {
	a, p, ids := storyFixture(t, 2)
	names := strings.Fields("沈砚 陆遥 白露 云川 青禾")
	events := strings.Fields("重逢 旅馆 告别 结盟 黄昏 暴雨 归来 揭露 复仇 治疗")
	questions := strings.Fields("再会 客栈 离别 联手 傍晚 雷雨 返回 公开 报仇 医治")
	blocks := []Block{}
	facts := []StoryEntry{}
	for _, name := range names {
		for _, event := range events {
			id := newID()
			statement := fmt.Sprintf("%s在渡口的%s发生于第%d天", name, event, len(blocks)+1)
			blocks = append(blocks, Block{id, statement + "。当时不曾公开这个秘密。"})
			facts = append(facts, StoryEntry{Block: id, Name: statement, Read: ids[1]})
		}
	}
	c, e := a.SaveDraft(p, ids[0], 0, blocks, newID())
	must(t, e)
	c, e = a.FinalizeChapter(p, StoryFinal{Chapter: c.ID, Version: c.Version, Operation: newID(), Facts: facts})
	must(t, e)
	hidden, e := a.FindFacts(p, ids[0], "读者", "沈砚")
	must(t, e)
	if len(hidden) != 0 {
		t.Fatal("提前披露")
	}
	hits := 0
	for i, name := range names {
		for j, q := range questions {
			results, e := a.FindFacts(p, ids[1], "作者", name+"何时"+q+"？")
			must(t, e)
			if len(results) > 5 {
				t.Fatal("证据过多")
			}
			for _, r := range results {
				if r.Block == blocks[10*i+j].ID {
					ev, e := a.GetEvidence(p, ids[1], "作者", r.ID)
					must(t, e)
					if ev.Text != blocks[10*i+j].Text {
						t.Fatal("定位错误")
					}
					hits++
					break
				}
			}
		}
	}
	t.Logf("50 个合成事实问题，前五命中 %d 个", hits)
	if hits < 45 {
		t.Fatal("未达到前五召回目标")
	}
	_, e = a.SaveDraft(p, ids[0], c.Version, []Block{{newID(), "全章重写"}}, newID())
	must(t, e)
	stale, e := a.FindFacts(p, ids[1], "作者", "沈砚")
	must(t, e)
	if len(stale) != 0 {
		t.Fatal("旧证据已失效")
	}
}

func TestAuthorReviewScope(t *testing.T) {
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	b, e := a.CreateProject(Project{Title: "归途", Mode: "长篇"})
	must(t, e)
	c, e := a.SaveDraft(b.ID, b.LastID, 0, []Block{{"a", "雾里传来脚步。"}, {"b", "他为何放弃渡船？"}}, newID())
	must(t, e)
	s, e := a.SaveSection(b.ID, Section{Title: "未来"})
	must(t, e)
	_, e = a.SaveDraft(b.ID, s.ID, 0, []Block{{"z", "后章秘密"}}, newID())
	must(t, e)
	for _, task := range []string{"前情摘要", "一致性检查"} {
		q := AIRequest{Task: task, Observer: "作者", Limit: 1024, ProjectID: b.ID, ChapterID: c.ID, Version: c.Version}
		text, e := a.prompt(q, Provider{})
		must(t, e)
		if !strings.Contains(text, "雾里传来脚步。") || !strings.Contains(text, "他为何放弃渡船？") || strings.Contains(text, "后章秘密") {
			t.Fatalf("%s 上下文范围不符", task)
		}
		q.Observer = "读者"
		if _, e = a.prompt(q, Provider{}); e == nil {
			t.Fatal("读者视角不应发送全章")
		}
		q.Observer = "作者"
		q.Refs = []string{"任意卡片"}
		if _, e = a.prompt(q, Provider{}); e == nil || !strings.Contains(e.Error(), "SCOPE_DENIED") {
			t.Fatal("禁止拼接素材", e)
		}
	}
}
