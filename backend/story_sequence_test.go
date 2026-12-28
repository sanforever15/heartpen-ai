package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestStorySequence(t *testing.T) {
	for seed := uint64(1); seed <= 6; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(seed, 19))
			a, p, order := storyFixture(t, 6)
			src, e := a.SaveCharacter(p, StoryEntry{Name: "甲", From: order[0], To: order[4], Read: order[4]})
			must(t, e)
			dst, e := a.SaveCharacter(p, StoryEntry{Name: "乙", From: order[0], Read: order[0]})
			must(t, e)
			start := ""
			drafts := map[string]Chapter{}
			clue, e := a.SaveClue(p, StoryEntry{Name: "旧信", From: order[1], Due: order[3]})
			must(t, e)
			sect, e := a.SaveWorldEntry(p, StoryEntry{Name: "山门", Kind: "宗门", From: order[0]})
			must(t, e)
			_, e = a.SaveRelation(p, StoryEntry{Left: dst.ID, Right: sect.ID, From: order[0], Name: "归属"})
			must(t, e)
			plan := ""
			actions := []string{"调序", "调序", "调序", "合并或撤销", "合并或撤销", "改稿", "改稿", "规划", "势力", "伏笔", "普通备份", "扩展备份"}
			for round := range 4 {
				for step, index := range rng.Perm(len(actions)) {
					action := actions[index]
					t.Logf("第 %d 步 %s", round*len(actions)+step+1, action)
					switch action {
					case "调序":
						i := 1 + rng.IntN(len(order)-2)
						_, e = a.MoveSection(p, order[i], 1)
						if order[i] == start && order[i+1] == src.To || order[i] == clue.From && order[i+1] == clue.Due {
							if e == nil {
								t.Fatal("越界调序未回滚")
							}
						} else {
							must(t, e)
							order[i], order[i+1] = order[i+1], order[i]
						}
					case "合并或撤销":
						if start == "" {
							start = order[rng.IntN(slices.Index(order, src.To)+1)]
							m, err := a.PreviewMerge(p, start, src.ID, dst.ID)
							must(t, err)
							must(t, a.MergeCharacters(p, start, src.ID, dst.ID, "甲", "密令", m.Token))
						} else {
							u, err := a.PreviewUndoMerge(p, dst.ID)
							must(t, err)
							must(t, a.UndoMerge(p, dst.ID, u.Token))
							start = ""
						}
					case "规划":
						plan = fmt.Sprintf("总纲 %d", round)
						must(t, a.SavePlan(p, "总纲", plan))
					case "势力":
						sect.Name = fmt.Sprintf("山门%d", round)
						_, e = a.SaveWorldEntry(p, sect)
						must(t, e)
					case "伏笔":
						first := slices.Index(order, clue.From)
						clue.Due = order[first+rng.IntN(len(order)-first)]
						_, e = a.SaveClue(p, clue)
						must(t, e)
					case "改稿":
						id := order[rng.IntN(len(order))]
						base, op := drafts[id].Version, newID()
						draft, e := a.SaveDraft(p, id, base, []Block{{"p", "中间稿"}}, newID())
						must(t, e)
						if draft.Version != base+1 {
							t.Fatal("连续改稿版本异常")
						}
						base++
						blocks := []Block{{"p", fmt.Sprintf("第%d轮第%d步", round, step)}}
						for range 2 {
							got, err := a.SaveDraft(p, id, base, blocks, op)
							must(t, err)
							if got.Version != base+1 || !slices.Equal(got.Blocks, blocks) {
								t.Fatal("保存或重试结果异常", got)
							}
						}
						drafts[id] = Chapter{Version: base + 1, Blocks: blocks}
					default:
						var data []byte
						if action == "普通备份" {
							data, e = a.archive(p)
						} else {
							data, _, e = a.extendedArchive(p)
						}
						must(t, e)
						book, err := a.restore(data)
						must(t, err)
						if book.ID == p {
							t.Fatal("恢复覆盖了原作品")
						}
						p = book.ID
					}
					list, err := a.ListSections(p)
					must(t, err)
					plans, err := a.ListPlans(p)
					must(t, err)
					if plans["总纲"] != plan {
						t.Fatal("总纲不一致")
					}
					if len(list) != len(order) {
						t.Fatal("目录长度改变")
					}
					end := slices.Index(order, src.To)
					for i, id := range order {
						got, err := a.readChapter(p, id)
						must(t, err)
						want := drafts[id]
						if list[i].ID != id || got.Version != want.Version || want.Version > 0 && !slices.Equal(got.Blocks, want.Blocks) {
							t.Fatalf("第 %d 章目录或正文异常", i+1)
						}
						for _, who := range []string{"作者", "读者"} {
							visible := i <= end && (who == "作者" || i == end)
							merged := visible && start != "" && i >= slices.Index(order, start)
							g, err := a.QueryGraph(p, id, who, GraphFilter{})
							must(t, err)
							if who == "作者" {
								group, err := storyFind(g.Nodes, sect.ID)
								must(t, err)
								if group.Name != sect.Name || len(g.Edges) != 1 || g.Edges[0].Right != sect.ID {
									t.Fatal("势力或关系丢失")
								}
								if i >= slices.Index(order, clue.From) {
									item, err := storyFind(g.Nodes, clue.ID)
									must(t, err)
									if item.Due != clue.Due {
										t.Fatal("伏笔期限变化")
									}
								}
							}
							target, err := storyFind(g.Nodes, dst.ID)
							must(t, err)
							_, absent := storyFind(g.Nodes, src.ID)
							if (absent == nil) != (visible && !merged) || (target.Alias == "甲") != merged || (target.Detail == "密令") != merged {
								t.Fatalf("第 %d 章%s图谱异常 %+v", i+1, who, g.Nodes)
							}
						}
					}
				}
			}
		})
	}
}
