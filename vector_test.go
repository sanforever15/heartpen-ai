package main

import (
	"context"
	"os"
	"testing"
)

func TestBGE(t *testing.T) {
	if os.Getenv("HEARTPEN_TEST_BGE") != "1" {
		t.Skip("仅在配置本地向量模型后启用")
	}
	notes := []LibraryNote{}
	for _, tc := range recallCases {
		notes = append(notes, LibraryNote{ID: newID(), Evidence: tc[1], Title: "笔记"})
	}
	got, e := vectorRank(context.Background(), "build/bin/向量模型", notes, "多年未见的两人再次碰面")
	must(t, e)
	hit := false
	for i, n := range got[:min(len(got), 5)] {
		if n.ID == notes[0].ID {
			t.Logf("重逢段落排名 %d", i+1)
			hit = true
		}
	}
	if !hit {
		t.Fatal("前五项未定位重逢段落")
	}
	got, e = vectorRank(context.Background(), "build/bin/向量模型", notes, notes[0].Evidence)
	must(t, e)
	if len(got) == 0 || got[0].ID != notes[0].ID {
		t.Fatal("未将原文命中排在首位")
	}
	if _, e = vectorRank(context.Background(), t.TempDir(), notes, "重逢"); e == nil {
		t.Fatal("模型缺失必须报告失败")
	}
}
