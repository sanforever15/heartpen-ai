package ai_test

import (
	"fmt"
	"strings"
	"testing"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
)

func TestFactRecall(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 2)
	names := strings.Fields("沈砚 陆遥 白露 云川 青禾")
	events := strings.Fields("重逢 旅馆 告别 结盟 黄昏 暴雨 归来 揭露 复仇 治疗")
	questions := strings.Fields("再会 客栈 离别 联手 傍晚 雷雨 返回 公开 报仇 医治")
	blocks := []store.Block{}
	facts := []store.StoryEntry{}
	for _, name := range names {
		for _, event := range events {
			id := store.NewID()
			statement := fmt.Sprintf("%s在渡口的%s发生于第%d天", name, event, len(blocks)+1)
			blocks = append(blocks, store.Block{ID: id, Text: statement + "。当时不曾公开这个秘密。"})
			facts = append(facts, store.StoryEntry{Block: id, Name: statement, Read: ids[1]})
		}
	}
	c, e := a.SaveDraft(p, ids[0], 0, blocks, store.NewID())
	testutil.Must(t, e)
	c, e = a.FinalizeChapter(p, memory.StoryFinal{Chapter: c.ID, Version: c.Version, Operation: store.NewID(), Facts: facts})
	testutil.Must(t, e)
	hidden, e := a.FindFacts(p, ids[0], "读者", "沈砚")
	testutil.Must(t, e)
	if len(hidden) != 0 {
		t.Fatal("提前披露")
	}
	hits := 0
	for i, name := range names {
		for j, q := range questions {
			results, e := a.FindFacts(p, ids[1], "作者", name+"何时"+q+"？")
			testutil.Must(t, e)
			if len(results) > 5 {
				t.Fatal("证据过多")
			}
			for _, r := range results {
				if r.Block == blocks[10*i+j].ID {
					ev, e := a.GetEvidence(p, ids[1], "作者", r.ID)
					testutil.Must(t, e)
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
	_, e = a.SaveDraft(p, ids[0], c.Version, []store.Block{{ID: store.NewID(), Text: "全章重写"}}, store.NewID())
	testutil.Must(t, e)
	stale, e := a.FindFacts(p, ids[1], "作者", "沈砚")
	testutil.Must(t, e)
	if len(stale) != 0 {
		t.Fatal("旧证据已失效")
	}
}

func TestAuthorReviewScope(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	b, e := a.CreateProject(creation.Project{Title: "归途", Mode: "长篇"})
	testutil.Must(t, e)
	c, e := a.SaveDraft(b.ID, b.LastID, 0, []store.Block{{ID: "a", Text: "雾里传来脚步。"}, {ID: "b", Text: "他为何放弃渡船？"}}, store.NewID())
	testutil.Must(t, e)
	s, e := a.SaveSection(b.ID, creation.Section{Title: "未来"})
	testutil.Must(t, e)
	_, e = a.SaveDraft(b.ID, s.ID, 0, []store.Block{{ID: "z", Text: "后章秘密"}}, store.NewID())
	testutil.Must(t, e)
	for _, task := range []string{"前情摘要", "一致性检查"} {
		q := models.AIRequest{Task: task, Observer: "作者", Limit: 1024, ProjectID: b.ID, ChapterID: c.ID, Version: c.Version}
		text, e := ai.Prompt(a.AI, q, models.Provider{})
		testutil.Must(t, e)
		if !strings.Contains(text, "雾里传来脚步。") || !strings.Contains(text, "他为何放弃渡船？") || strings.Contains(text, "后章秘密") {
			t.Fatalf("%s 上下文范围不符", task)
		}
		q.Observer = "读者"
		if _, e = ai.Prompt(a.AI, q, models.Provider{}); e == nil {
			t.Fatal("读者视角不应发送全章")
		}
		q.Observer = "作者"
		q.Refs = []string{"任意卡片"}
		if _, e = ai.Prompt(a.AI, q, models.Provider{}); e == nil || !strings.Contains(e.Error(), "SCOPE_DENIED") {
			t.Fatal("禁止拼接素材", e)
		}
	}
}
