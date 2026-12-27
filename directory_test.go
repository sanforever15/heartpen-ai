package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
