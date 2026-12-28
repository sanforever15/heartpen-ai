package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMissingChapterDraft(t *testing.T) {
	for i := range 3 {
		a, p, c := storyFixture(t, 3)
		_, e := a.SaveDraft(p, c[(i+1)%3], 0, []Block{{"keep", "保留正文"}}, newID())
		must(t, e)
		db, e := a.project(p)
		must(t, e)
		_, e = db.Exec("DELETE FROM drafts WHERE chapter_id=?", c[i])
		must(t, e)
		reader, e := openApp(a.root)
		must(t, e)
		t.Cleanup(reader.close)
		text, e := reader.rescueText(p)
		must(t, e)
		if !strings.Contains(text, "保留正文") || strings.Count(text, "【缺少正文】") != 1 || !strings.Contains(text, "不完整") {
			t.Fatal(text)
		}
		for _, app := range []*App{a, reader} {
			books, e := app.ListProjects()
			must(t, e)
			if books[0].Status != "异常" {
				t.Errorf("第%d章缺稿未标记", i+1)
			}
			if _, e = app.ListSections(p); e == nil {
				t.Error("目录静默跳过缺稿")
			}
			if _, e = app.ExportProject(p, "", false); e == nil || !strings.Contains(e.Error(), "缺少正文") {
				t.Fatal("全书导出必须明确指出缺稿", e)
			}
			if _, e = app.rangeText(p, c[0], c[2], false); e == nil {
				t.Error("缺稿仍可导出全书")
			}
			intact := c[(i+1)%3]
			_, e = app.rangeText(p, intact, intact, false)
			must(t, e)
		}
		if _, e := a.archive(p); e == nil {
			t.Fatal("缺稿仍能生成普通备份")
		}
		if _, _, e := a.extendedArchive(p); e == nil {
			t.Fatal("缺稿仍能生成扩展备份")
		}
	}
}

func TestDraftIntegrity(t *testing.T) {
	a, p, c := storyFixture(t, 2)
	_, err := a.SaveDraft(p, c[0], 0, []Block{{"ok", "雨 🌧"}}, newID())
	must(t, err)
	db, err := a.project(p)
	must(t, err)
	_, err = a.archive(p)
	must(t, err)
	for _, raw := range []string{"[]", "null", "{", `[{"id":"","text":""}]`, `[{"id":"x"},{"id":"y","text":""}]`,
		`[{"id":"x","text":null}]`, `[{"id":"x","text":1}]`, `[{"id":"x","text":""},{"id":"x","text":""}]`,
		`[{"id":"x","text":"字数不符"}]`, `[{"id":"x","text":1},{"id":"y","text":"可读段落"}]`} {
		t.Run(raw, func(t *testing.T) {
			_, err := db.Exec("UPDATE drafts SET blocks_json=?,version=0 WHERE chapter_id=?", raw, c[1])
			must(t, err)
			books, err := a.ListProjects()
			must(t, err)
			if books[0].Status != "异常" || !strings.Contains(books[0].Summary, "第2章") {
				t.Error("书架未定位损坏章节")
			}
			if _, err = a.ReadChapter(p, c[1]); err == nil {
				t.Error("损坏的章节仍可打开")
			}
			if text, err := a.rangeText(p, c[0], c[1], false); err == nil || text != "" {
				t.Error("仍可导出残缺正文")
			}
			text, err := a.rangeText(p, c[0], c[0], false)
			must(t, err)
			if !strings.Contains(text, "雨 🌧") {
				t.Fatal("未能单独导出完好章节")
			}
			text, err = a.rescueText(p)
			must(t, err)
			if !strings.Contains(text, "【正文") || !strings.Contains(text, "雨 🌧") {
				t.Error("抢救副本未标明异常或丢失正常正文")
			}
			if strings.Contains(raw, "可读段落") && !strings.Contains(text, "可读段落") {
				t.Error("坏段落导致同章其他文字丢失")
			}
			if _, err = a.SaveDraft(p, c[1], 0, []Block{{"new", "覆盖"}}, newID()); err == nil {
				t.Error("覆盖了损坏的章节")
			}
		})
	}
}

func TestStorageFailure(t *testing.T) {
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	p, e := a.CreateProject(Project{Title: "故障演练", Mode: "长篇"})
	must(t, e)
	db, e := a.project(p.ID)
	must(t, e)
	other, e := database(filepath.Join(a.root, p.ID+".db"), false)
	must(t, e)
	defer other.Close()
	_, e = db.Exec("PRAGMA busy_timeout=5")
	must(t, e)
	_, e = other.Exec("BEGIN IMMEDIATE")
	must(t, e)
	blocks := []Block{{newID(), strings.Repeat("水", 100000)}}
	save := func() { _, e = a.SaveDraft(p.ID, p.LastID, 0, blocks, "重试") }
	save()
	if e == nil || !strings.Contains(e.Error(), "DB_BUSY") {
		t.Fatalf("写锁 %v", e)
	}
	_, e = other.Exec("ROLLBACK")
	must(t, e)
	_, e = db.Exec("PRAGMA max_page_count=1")
	must(t, e)
	save()
	if e == nil || !strings.Contains(e.Error(), "DISK_FULL") {
		t.Fatalf("空间 %v", e)
	}
	_, e = db.Exec("PRAGMA max_page_count=10000")
	must(t, e)
	save()
	must(t, e)
	c, e := a.ReadChapter(p.ID, p.LastID)
	must(t, e)
	if c.Version != 1 || c.Blocks[0] != blocks[0] {
		t.Fatal("失败后重试丢稿")
	}
}

func TestDirectoryAndPurge(t *testing.T) {
	a, e := openApp(t.TempDir())
	must(t, e)
	defer a.close()
	b, e := a.CreateProject(Project{Title: "海", Mode: "中长篇"})
	must(t, e)
	if _, e = a.SaveSection(b.ID, Section{Title: "错误", Volume: "甲//乙"}); e == nil {
		t.Fatal("非法层级")
	}
	end, e := a.SaveSection(b.ID, Section{Title: "尾声", Volume: "终章"})
	must(t, e)
	mid, e := a.SaveSection(b.ID, Section{Title: "海岸", Volume: " 上卷 / 初识 ", Before: end.ID})
	must(t, e)
	if mid.Volume != "上卷/初识" {
		t.Fatal(mid)
	}
	data, e := a.rangeText(b.ID, mid.ID, end.ID, true)
	must(t, e)
	if !strings.Contains(data, "## 海岸") || !strings.Contains(data, "## 尾声") || strings.Contains(data, "第一章") {
		t.Fatal(data)
	}
	if _, e = a.rangeText(b.ID, end.ID, mid.ID, false); e == nil {
		t.Fatal("倒序范围")
	}
	ar, e := a.archive(b.ID)
	must(t, e)
	verified, e := verifyRestore(ar)
	must(t, e)
	if !strings.Contains(verified.Title, "海") {
		t.Fatal(verified)
	}
	a.CloseProject()
	must(t, a.SetProjectStatus(b.ID, "回收站"))
	impact, e := a.PreviewImpact(b.ID)
	must(t, e)
	if impact.Chapters != 3 {
		t.Fatal(impact)
	}
	must(t, a.SetProjectStatus(b.ID, "在写"))
	must(t, a.SetProjectStatus(b.ID, "回收站"))
	if a.PurgeProject(b.ID, b.Title, impact.Token) == nil {
		t.Fatal("复用旧凭据")
	}
	impact, e = a.PreviewImpact(b.ID)
	must(t, e)
	a.impact.expires = time.Now().Add(-time.Second)
	if a.PurgeProject(b.ID, b.Title, impact.Token) == nil {
		t.Fatal("过期凭据")
	}
	impact, e = a.PreviewImpact(b.ID)
	must(t, e)
	must(t, a.PurgeProject(b.ID, b.Title, impact.Token))
	if a.PurgeProject(b.ID, b.Title, impact.Token) == nil {
		t.Fatal("重复删除")
	}
}
