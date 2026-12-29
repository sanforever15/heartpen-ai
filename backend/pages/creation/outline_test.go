package creation_test

import (
	"strings"
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/graph"
	"heartpen-ai/pages/models"
	"heartpen-ai/pages/shared"
)

func TestVolumeProgress(t *testing.T) {
	a, p, ids := testutil.StoryFixture(t, 2)
	_, err := a.SaveSection(p, creation.Section{ID: ids[0], Title: "潮声", Volume: "第一卷/雾港"})
	testutil.Must(t, err)
	key := "场景/" + ids[0]
	for scope, body := range map[string]string{"卷/第一卷": "寻找渡船", "卷/第一卷/雾港": "追问船票", "卷/第一卷/雾港外": "相邻卷不可见", "卷/第一卷外": "其他卷不可见", key: "- [ ] 到达码头"} {
		testutil.Must(t, a.SavePlan(p, scope, body))
	}
	q := models.AIRequest{ProjectID: p, ChapterID: ids[0], Observer: "作者", Task: "续写", Limit: 100}
	msg, err := ai.Prompt(a.AI, q, models.Provider{})
	testutil.Must(t, err)
	if !strings.Contains(msg, "寻找渡船") || strings.Index(msg, "寻找渡船") >= strings.Index(msg, "追问船票") || !strings.Contains(msg, "到达码头") || strings.Contains(msg, "不可见") {
		t.Fatal(msg)
	}
	q.SkipPlan = true
	msg, err = ai.Prompt(a.AI, q, models.Provider{})
	testutil.Must(t, err)
	if strings.Contains(msg, "寻找渡船") || strings.Contains(msg, "到达码头") {
		t.Fatal("关闭引用后仍发送规划")
	}
	testutil.Must(t, a.SavePlanAt(p, key, "- [ ] 到达码头", "- [x] 到达码头"))
	if a.SavePlanAt(p, key, "- [ ] 到达码头", "旧稿") == nil {
		t.Fatal("旧任务覆盖新进度")
	}
	ch := testutil.MemoryFinal(t, a, p, ids[0], "潮声渐近。")
	list, err := a.MoveSection(p, ids[0], 1)
	testutil.Must(t, err)
	if list[1].Progress != "已定稿" || list[0].Progress != "未动笔" {
		t.Fatal(list)
	}
	_, err = a.SaveDraft(p, ids[0], ch.Version, []store.Block{{ID: "p", Text: "潮声又起。"}}, store.NewID())
	testutil.Must(t, err)
	data, err := shared.BuildArchive(a.Shared, p)
	testutil.Must(t, err)
	copy, err := shared.Restore(a.Shared, data)
	testutil.Must(t, err)
	list, err = a.ListSections(copy.ID)
	testutil.Must(t, err)
	plans, err := a.ListPlans(copy.ID)
	testutil.Must(t, err)
	if list[1].Progress != "待重新定稿" || plans[key] != "- [x] 到达码头" {
		t.Fatal(list, plans)
	}
}

func TestMoveMergeTiming(t *testing.T) {
	for _, later := range []string{"来源", "目标", "合并版本"} {
		t.Run(later, func(t *testing.T) {
			a, p, c := testutil.StoryFixture(t, 4)
			left, right := c[0], c[0]
			if later == "来源" {
				left = c[1]
			}
			if later == "目标" {
				right = c[1]
			}
			src, e := a.SaveCharacter(p, store.StoryEntry{Name: "夜行者", From: left})
			testutil.Must(t, e)
			dst, e := a.SaveCharacter(p, store.StoryEntry{Name: "渡客", From: right})
			testutil.Must(t, e)
			m, e := a.PreviewMerge(p, c[2], src.ID, dst.ID)
			testutil.Must(t, e)
			testutil.Must(t, a.MergeCharacters(p, c[2], src.ID, dst.ID, "夜行者", "密令", m.Token))
			move := c[2]
			if later == "合并版本" {
				next, e := a.GetCharacter(p, c[3], "作者", dst.ID)
				testutil.Must(t, e)
				next.From, next.Detail = c[3], "新密令"
				_, e = a.SaveCharacter(p, next)
				testutil.Must(t, e)
				move = c[3]
			}
			if _, e = a.MoveSection(p, move, -1); e == nil || !strings.Contains(e.Error(), "合并") {
				t.Error("未拦截错误的合并时间", e)
			}
			sections, e := a.ListSections(p)
			testutil.Must(t, e)
			if sections[2].ID != c[2] {
				t.Error("目录没有回滚")
			}
			u, e := a.PreviewUndoMerge(p, dst.ID)
			testutil.Must(t, e)
			testutil.Must(t, a.UndoMerge(p, dst.ID, u.Token))
			_, e = a.MoveSection(p, move, -1)
			testutil.Must(t, e)
		})
	}
}

func TestMergeEnd(t *testing.T) {
	for _, tc := range []string{"来源", "目标", "后续版本"} {
		t.Run(tc, func(t *testing.T) {
			a, p, c := testutil.StoryFixture(t, 4)
			left, right := store.StoryEntry{Name: "甲", From: c[0]}, store.StoryEntry{Name: "乙", From: c[0]}
			pos := 1
			if tc == "后续版本" {
				pos = 2
			}
			if tc == "目标" {
				right.To = c[pos+1]
			} else {
				left.To = c[pos+1]
			}
			src, e := a.SaveCharacter(p, left)
			testutil.Must(t, e)
			dst, e := a.SaveCharacter(p, right)
			testutil.Must(t, e)
			m, e := a.PreviewMerge(p, c[1], src.ID, dst.ID)
			testutil.Must(t, e)
			testutil.Must(t, a.MergeCharacters(p, c[1], src.ID, dst.ID, "甲", "密令", m.Token))
			if pos == 2 {
				next, e := a.GetCharacter(p, c[1], "作者", dst.ID)
				testutil.Must(t, e)
				next.From, next.Detail = c[2], "新密令"
				_, e = a.SaveCharacter(p, next)
				testutil.Must(t, e)
			}
			if _, e = a.MoveSection(p, c[pos], 1); e == nil || !strings.Contains(e.Error(), "合并") {
				t.Errorf("允许越过结束章 %v", e)
			}
			sections, e := a.ListSections(p)
			testutil.Must(t, e)
			if sections[pos].ID != c[pos] {
				t.Error("未回滚目录")
			}
			u, e := a.PreviewUndoMerge(p, dst.ID)
			testutil.Must(t, e)
			testutil.Must(t, a.UndoMerge(p, dst.ID, u.Token))
			_, e = a.MoveSection(p, c[pos], 1)
			testutil.Must(t, e)
		})
	}
}

func TestMergeLatestInterval(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 4)
	src, e := a.SaveCharacter(p, store.StoryEntry{Name: "甲", From: c[0]})
	testutil.Must(t, e)
	dst, e := a.SaveCharacter(p, store.StoryEntry{Name: "乙", From: c[0]})
	testutil.Must(t, e)
	src.From, src.To = c[1], c[2]
	src, e = a.SaveCharacter(p, src)
	testutil.Must(t, e)
	m, e := a.PreviewMerge(p, c[2], src.ID, dst.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.MergeCharacters(p, c[2], src.ID, dst.ID, "甲", "密令", m.Token))
	src.To = c[1]
	if _, e = a.SaveCharacter(p, src); e == nil {
		t.Error("允许把最新档案结束章改到合并之前")
	}
	merged, e := a.GetCharacter(p, c[2], "作者", dst.ID)
	testutil.Must(t, e)
	if merged.Alias != "甲" {
		t.Error("结束章应包含在有效期内")
	}
	merged.From = c[3]
	if _, e = a.SaveCharacter(p, merged); e == nil {
		t.Error("过期档案仍可写入合并版本")
	}
	independent, e := a.GetCharacter(p, c[3], "作者", dst.ID)
	testutil.Must(t, e)
	independent.From, independent.Detail = c[3], "独自渡江"
	_, e = a.SaveCharacter(p, independent)
	testutil.Must(t, e)
	last, e := a.GetCharacter(p, c[3], "作者", dst.ID)
	testutil.Must(t, e)
	if last.Alias != "" || last.Detail != "独自渡江" {
		t.Fatal(last)
	}
}

func TestMoveAffiliation(t *testing.T) {
	a, p, c := testutil.AffiliationFixture(t)
	_, err := a.MoveSection(p, c[2], -1)
	if err == nil || !strings.Contains(err.Error(), "归属") {
		t.Errorf("漏检调序冲突 %v", err)
	}
	sections, err := a.ListSections(p)
	testutil.Must(t, err)
	if sections[1].ID != c[1] {
		t.Error("调序失败未回滚")
	}
	req, err := ai.Prompt(a.AI, models.AIRequest{ProjectID: p, ChapterID: c[2], Observer: "读者", Task: "构思", Text: "下一幕", Limit: 1024}, models.Provider{})
	testutil.Must(t, err)
	if strings.Count(req, "归属") != 1 || !strings.Contains(req, "顾 归属 乙门") {
		t.Error(req)
	}
}

func TestMoveRelationBounds(t *testing.T) {
	a, p, c := testutil.AffiliationFixture(t)
	t.Run("宗门延长与反向重复", func(t *testing.T) {
		a, p, c := testutil.StoryFixture(t, 3)
		person, err := a.SaveCharacter(p, store.StoryEntry{Name: "顾", From: c[0]})
		testutil.Must(t, err)
		first, err := a.SaveWorldEntry(p, store.StoryEntry{Kind: "宗门", Name: "甲门", From: c[0], To: c[1]})
		testutil.Must(t, err)
		second, err := a.SaveWorldEntry(p, store.StoryEntry{Kind: "宗门", Name: "乙门", From: c[0]})
		testutil.Must(t, err)
		_, err = a.SaveRelation(p, store.StoryEntry{Left: person.ID, Right: first.ID, Name: "归属", From: c[0]})
		testutil.Must(t, err)
		_, err = a.SaveRelation(p, store.StoryEntry{Left: person.ID, Right: second.ID, Name: "归属", From: c[2]})
		testutil.Must(t, err)
		first.To = c[2]
		if _, err = a.SaveWorldEntry(p, first); err == nil {
			t.Fatal("延长宗门有效期造成双重归属")
		}
		_, err = a.SaveRelation(p, store.StoryEntry{Left: first.ID, Right: second.ID, Name: "结盟", From: c[0]})
		testutil.Must(t, err)
		if _, err = a.SaveRelation(p, store.StoryEntry{Left: second.ID, Right: first.ID, Name: "结盟", From: c[1], Both: true}); err == nil {
			t.Fatal("双向关系重复覆盖已有单向关系")
		}
	})
	if _, err := a.MoveSection(p, c[1], -1); err == nil {
		t.Error("允许关系结束章排在生效章之前")
	}
	for _, kind := range []string{"人物", "宗门", "技能", "地点"} {
		t.Run(kind, func(t *testing.T) {
			a, p, c := testutil.StoryFixture(t, 4)
			left, err := a.SaveCharacter(p, store.StoryEntry{Name: "林", From: c[0]})
			testutil.Must(t, err)
			save := a.SaveWorldEntry
			r := store.StoryEntry{From: c[2], Name: "归属"}
			if kind == "人物" {
				save = a.SaveCharacter
				r.Name = "师徒"
			}
			if kind == "技能" {
				r.Name = "习得"
			}
			if kind == "地点" {
				left, err = a.SaveWorldEntry(p, store.StoryEntry{Name: "山门", Kind: "地点", From: c[0]})
				testutil.Must(t, err)
				r.Name = "步行"
			}
			right, err := save(p, store.StoryEntry{Name: "乙", Kind: kind, From: c[0]})
			testutil.Must(t, err)
			right.From, right.To = c[1], c[3]
			right, err = save(p, right)
			testutil.Must(t, err)
			r.Left, r.Right = left.ID, right.ID
			if kind == "地点" {
				_, err = a.SaveRoute(p, r)
			} else {
				_, err = a.SaveRelation(p, r)
			}
			testutil.Must(t, err)
			if _, err = a.MoveSection(p, c[2], 1); err == nil {
				t.Error("关系越过端点结束章")
			}
			right.To = c[1]
			if _, err = save(p, right); err == nil {
				t.Error("缩短端点有效期使关系失效")
			}
			right.To = c[2]
			_, err = save(p, right)
			testutil.Must(t, err)
			g, err := a.QueryGraph(p, c[2], "作者", graph.GraphFilter{})
			testutil.Must(t, err)
			if len(g.Edges) != 1 {
				t.Fatal("结束章应保留关系")
			}
			if kind == "人物" {
				// 模拟旧版已经存下关系晚于一方退场的作品。
				db, err := a.Store.Project(p)
				testutil.Must(t, err)
				_, err = db.Exec("UPDATE story_entries SET body=json_set(body,'$.to',?) WHERE id=?", c[1], left.ID)
				testutil.Must(t, err)
				_, err = db.Exec("UPDATE story_entries SET body=json_set(body,'$.to',?) WHERE id=? AND chapter=?", c[1], right.ID, c[1])
				testutil.Must(t, err)
				if _, err = shared.BuildArchive(a.Shared, p); err == nil {
					t.Fatal("普通备份放行过期关系")
				}
				b, _, err := shared.ExtendedArchive(a.Shared, p)
				testutil.Must(t, err)
				if _, err = shared.VerifyRestore(b); err == nil {
					t.Fatal("扩展试恢复放行过期关系")
				}
				if _, err = shared.Restore(a.Shared, b); err == nil {
					t.Fatal("正式恢复放行过期关系")
				}
				_, err = save(p, right)
				testutil.Must(t, err)
				if _, err = shared.BuildArchive(a.Shared, p); err == nil {
					t.Fatal("尚有一方过期却能通过备份校验")
				}
				_, err = a.SaveCharacter(p, left)
				testutil.Must(t, err)
				_, err = shared.BuildArchive(a.Shared, p)
				testutil.Must(t, err)
			}
		})
	}
}

func TestMoveBeforeCharacter(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	src, err := a.SaveCharacter(p, store.StoryEntry{Name: "甲", From: c[0]})
	testutil.Must(t, err)
	dst, err := a.SaveCharacter(p, store.StoryEntry{Name: "乙", From: c[0]})
	testutil.Must(t, err)
	_, err = a.SaveRelation(p, store.StoryEntry{Left: src.ID, Right: dst.ID, Name: "结义", From: c[1]})
	testutil.Must(t, err)
	if _, err = a.MoveSection(p, c[1], -1); err == nil {
		t.Error("人物未登场就建立关系")
	}
}
