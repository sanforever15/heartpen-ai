package memory_test

import (
	"strings"
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/memory"
	"heartpen-ai/pages/models"
)

func TestReviewOldAffiliations(t *testing.T) {
	a, p, c := testutil.AffiliationFixture(t)
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	// 模拟旧版已保存的冲突目录。
	_, err = db.Exec("UPDATE sections SET sort_key=5-sort_key WHERE sort_key IN (2,3)")
	testutil.Must(t, err)
	issues, err := a.ReviewMemory(p, c[2], "作者")
	testutil.Must(t, err)
	if len(issues) != 1 || issues[0].Entry == "" || len(issues[0].Related) != 1 || !strings.Contains(issues[0].Reason, "甲门") || !strings.Contains(issues[0].Reason, "乙门") {
		t.Errorf("未提供两条冲突关系 %v", issues)
	}
	_, err = ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: c[2], Observer: "读者", Task: "构思", Text: "下一幕", Limit: 1024}, models.Provider{})
	if err == nil {
		t.Error("旧库冲突进入请求")
	}
	_, err = a.MoveSection(p, c[2], 1)
	testutil.Must(t, err)
	issues, err = a.ReviewMemory(p, c[2], "作者")
	testutil.Must(t, err)
	if len(issues) != 0 {
		t.Errorf("修正顺序后仍报冲突 %v", issues)
	}
}

func TestStoryRouteReview(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	north, err := a.SaveWorldEntry(p, store.StoryEntry{Name: "北门", Kind: "地点", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	pier, err := a.SaveWorldEntry(p, store.StoryEntry{Name: "潮汐台", Kind: "地点", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.SaveRoute(p, store.StoryEntry{Name: "步行", Left: north.ID, Right: pier.ID, Minutes: 30, From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	ch, err := creation.LoadChapter(a.Creation, p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	ch.Blocks[0].Text = "他步行从北门到潮汐台，一刻钟内往返。"
	if _, err = creation.SaveChapter(a.Creation, p, c[0], ch.Version, ch.Blocks, store.NewID(), ""); err != nil {
		t.Fatal(err)
	}
	issues, err := a.ReviewMemory(p, c[0], "作者")
	if err != nil || len(issues) != 1 || issues[0].Entry != r.ID || issues[0].Block != ch.Blocks[0].ID {
		t.Fatal(issues, err)
	}
}

func TestStoryItinerary(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	var stops []string
	for _, name := range []string{"北门", "木桥", "潮汐台"} {
		place, err := a.SaveWorldEntry(p, store.StoryEntry{Name: name, Kind: "地点", From: c[0]})
		if err != nil {
			t.Fatal(err)
		}
		stops = append(stops, place.ID)
	}
	for i, d := range []int{25, 30} {
		if _, err := a.SaveRoute(p, store.StoryEntry{Name: "步行", Left: stops[i], Right: stops[i+1], Minutes: d, From: c[0], Both: true}); err != nil {
			t.Fatal(err)
		}
	}
	ch, err := creation.LoadChapter(a.Creation, p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text      string
		conflicts int
	}{
		{"他步行从北门经木桥到潮汐台，全程只用了三十分钟。", 1},
		{"他步行从北门经木桥到潮汐台，全程一小时。", 0},
		{"他步行从北门经木桥到潮汐台，一个半小时往返。", 1},
		{"他步行从北门经木桥到潮汐台，一小时五十分钟往返。", 0},
		{"他骑马从北门经木桥到潮汐台，全程十分钟。", 0},
		{"他步行从北门到木桥半小时，又等了五分钟。", 0},
	} {
		ch.Blocks[0].Text = tc.text
		ch, err = a.SaveDraft(p, c[0], ch.Version, ch.Blocks, store.NewID())
		if err != nil {
			t.Fatal(err)
		}
		issues, err := a.ReviewMemory(p, c[0], "作者")
		if err != nil || len(issues) != tc.conflicts {
			t.Fatalf("%s %v %v", tc.text, issues, err)
		}
		if tc.conflicts == 1 && (!strings.Contains(issues[0].Reason, "木桥") || issues[0].Block != ch.Blocks[0].ID) {
			t.Fatal(issues)
		}
	}
}

func TestStoryWeather(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	rain, err := a.SaveWorldEntry(p, store.StoryEntry{Name: "凝潮术", Kind: "技能", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	fire, err := a.SaveWorldEntry(p, store.StoryEntry{Name: "听火诀", Kind: "技能", From: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.SaveRelation(p, store.StoryEntry{Name: "克制", Layer: "技能克制", Detail: "仅在雨中生效", Left: rain.ID, Right: fire.ID, From: c[0], Except: "灵符"})
	if err != nil {
		t.Fatal(err)
	}
	ch, err := creation.LoadChapter(a.Creation, p, c[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ text, want string }{
		{"凝潮术压制了听火诀。", "天气未知"},
		{"晴空万里，凝潮术压制了听火诀。", "晴"},
		{"夜间没有下雨，凝潮术压制了听火诀。", "无雨"},
		{"未下雨，凝潮术压制了听火诀。", "无雨"},
		{"先没下雨，后来下雨了，凝潮术压制了听火诀。", "天气未知"},
		{"大雨倾盆，凝潮术压制了听火诀。", ""},
		{"大雨倾盆，听火诀压制了凝潮术。", "方向"},
		{"晴空万里，靠灵符使凝潮术压制了听火诀。", ""},
		{"凝潮术与听火诀各有长处。", ""},
	} {
		ch.Blocks[0].Text = tc.text
		ch, err = a.SaveDraft(p, c[0], ch.Version, ch.Blocks, store.NewID())
		if err != nil {
			t.Fatal(err)
		}
		issues, err := a.ReviewMemory(p, c[0], "作者")
		if err != nil || tc.want == "" && len(issues) != 0 || tc.want != "" && (len(issues) != 1 || issues[0].Entry != r.ID || !strings.Contains(issues[0].Reason, tc.want)) {
			t.Fatalf("%s %v %v", tc.text, issues, err)
		}
	}
}

func TestStoryTravelModes(t *testing.T) {
	names := map[string]string{"n": "北门", "q": "木桥", "t": "潮汐台"}
	routes := []store.StoryEntry{{ID: "walk", Left: "n", Right: "q", Name: "步行", Minutes: 20}, {ID: "boat", Left: "q", Right: "t", Name: "乘船", Minutes: 35}}
	issue, found := memory.ReviewJourney("步行从北门到木桥，再乘船去潮汐台，全程半小时", names, routes)
	if !found || len(issue.Related) != 1 || issue.Related[0] != "boat" || !strings.Contains(issue.Reason, "55 分钟") {
		t.Fatal(issue)
	}
	routes[1].Minutes = 0
	if issue, found = memory.ReviewJourney("步行从北门到木桥，再乘船去潮汐台，全程半小时", names, routes); found {
		t.Fatal("未知航程不能推算", issue)
	}
}
