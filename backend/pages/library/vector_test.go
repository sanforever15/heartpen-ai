package library_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/library"
)

func TestBGE(t *testing.T) {
	if os.Getenv("HEARTPEN_TEST_BGE") != "1" {
		t.Skip("仅在配置本地向量模型后启用")
	}
	notes := []library.LibraryNote{}
	for _, tc := range recallCases {
		notes = append(notes, library.LibraryNote{ID: store.NewID(), Evidence: tc[1], Title: "笔记"})
	}
	const modelDir = "../../../build/bin/向量模型"
	scores, err := library.PassageScores(context.Background(), modelDir, []string{"在灯芯下找到船票。", "拿船票去渡口寻找船夫。"}, []string{"沈砚从灯芯下找到船票。", "沈砚揣着船票到了渡口，打听船夫下落。"})
	testutil.Must(t, err)
	if scores[0][0] < 0.80 || scores[1][0] >= 0.73 || scores[1][1] < 0.73 {
		t.Fatal("换词重复或章纲对照异常", scores)
	}
	got, e := library.VectorRank(context.Background(), modelDir, notes, "多年未见的两人再次碰面")
	testutil.Must(t, e)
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
	got, e = library.VectorRank(context.Background(), modelDir, notes, notes[0].Evidence)
	testutil.Must(t, e)
	if len(got) == 0 || got[0].ID != notes[0].ID {
		t.Fatal("未将原文命中排在首位")
	}
	needle := "琉璃塔的第七层藏着一张朱砂写成的藏宝图"
	long := []library.LibraryNote{{ID: "近似", Body: "琉璃塔的第五层刻着经文"}, {ID: "原文", Body: strings.Repeat("岸边雨声未歇。", 180) + needle}}
	got, e = library.VectorRank(context.Background(), modelDir, long, needle)
	testutil.Must(t, e)
	if len(got) != 2 || got[0].ID != "原文" {
		t.Fatal("长卡尾部未命中")
	}
	if _, e = library.VectorRank(context.Background(), t.TempDir(), notes, "重逢"); e == nil {
		t.Fatal("模型缺失必须报告失败")
	}
}
