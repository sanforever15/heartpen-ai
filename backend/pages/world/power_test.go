package world_test

import (
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
)

func TestWorldPowerConditions(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 1)
	one, err := a.SaveWorldEntry(p, store.StoryEntry{Kind: "技能", Name: "凝潮术", From: c[0], Read: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	two, err := a.SaveWorldEntry(p, store.StoryEntry{Kind: "技能", Name: "听火诀", From: c[0], Read: c[0]})
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.SaveRelation(p, store.StoryEntry{Name: "克制", Left: one.ID, Right: two.ID, From: c[0], Detail: "雨中、夜间", Except: "灵符、结界"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ scene, want string }{
		{"大雨倾盆，夜间", "适用"}, {"夜间", "待补充"}, {"夜间晴朗", "条件不符"}, {"雨中夜间有结界", "例外"},
		{"雨中转晴，夜间", "待补充"},
		{"夜间没有下雨", "条件不符"}, {"夜间未下雨", "条件不符"}, {"夜间没下雨", "条件不符"},
		{"夜间先没有下雨，后来下雨了", "待补充"},
	} {
		res, err := a.CheckPower(p, c[0], "作者", r.ID, tc.scene)
		if err != nil || res.State != tc.want {
			t.Fatal(tc, res, err)
		}
	}
	if _, err = a.CheckPower(p, c[0], "读者", r.ID, "雨中夜间"); err == nil {
		t.Fatal("泄露隐藏关系")
	}
}
