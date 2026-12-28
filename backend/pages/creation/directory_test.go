package creation_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"heartpen-ai/internal/desktop"
	"heartpen-ai/internal/store"
	"heartpen-ai/internal/testutil"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/shared"
)

func TestMissingChapterDraft(t *testing.T) {
	for i := range 3 {
		a, p, c := testutil.StoryFixture(t, 3)
		_, e := a.SaveDraft(p, c[(i+1)%3], 0, []store.Block{{ID: "keep", Text: "保留正文"}}, store.NewID())
		testutil.Must(t, e)
		db, e := a.Store.Project(p)
		testutil.Must(t, e)
		_, e = db.Exec("DELETE FROM drafts WHERE chapter_id=?", c[i])
		testutil.Must(t, e)
		reader, e := desktop.Open(a.Store.Root)
		testutil.Must(t, e)
		t.Cleanup(func() { desktop.Close(reader) })
		text, e := shared.RescueText(reader.Shared, p)
		testutil.Must(t, e)
		if !strings.Contains(text, "保留正文") || strings.Count(text, "【缺少正文】") != 1 || !strings.Contains(text, "不完整") {
			t.Fatal(text)
		}
		for _, app := range []*desktop.App{a, reader} {
			books, e := app.ListProjects()
			testutil.Must(t, e)
			if books[0].Status != "异常" {
				t.Errorf("第%d章缺稿未标记", i+1)
			}
			if _, e = app.ListSections(p); e == nil {
				t.Error("目录静默跳过缺稿")
			}
			if _, e = app.ExportProject(p, "", false); e == nil || !strings.Contains(e.Error(), "缺少正文") {
				t.Fatal("全书导出必须明确指出缺稿", e)
			}
			if _, e = creation.RangeText(app.Creation, p, c[0], c[2], false); e == nil {
				t.Error("缺稿仍可导出全书")
			}
			intact := c[(i+1)%3]
			_, e = creation.RangeText(app.Creation, p, intact, intact, false)
			testutil.Must(t, e)
		}
		if _, e := shared.BuildArchive(a.Shared, p); e == nil {
			t.Fatal("缺稿仍能生成普通备份")
		}
		if _, _, e := shared.ExtendedArchive(a.Shared, p); e == nil {
			t.Fatal("缺稿仍能生成扩展备份")
		}
	}
}

func TestDraftIntegrity(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	_, err := a.SaveDraft(p, c[0], 0, []store.Block{{ID: "ok", Text: "雨 🌧"}}, store.NewID())
	testutil.Must(t, err)
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	_, err = shared.BuildArchive(a.Shared, p)
	testutil.Must(t, err)
	for _, raw := range []string{"[]", "null", "{", `[{"id":"","text":""}]`, `[{"id":"x"},{"id":"y","text":""}]`,
		`[{"id":"x","text":null}]`, `[{"id":"x","text":1}]`, `[{"id":"x","text":""},{"id":"x","text":""}]`,
		`[{"id":"x","text":"字数不符"}]`, `[{"id":"x","text":1},{"id":"y","text":"可读段落"}]`} {
		t.Run(raw, func(t *testing.T) {
			_, err := db.Exec("UPDATE drafts SET blocks_json=?,version=0 WHERE chapter_id=?", raw, c[1])
			testutil.Must(t, err)
			books, err := a.ListProjects()
			testutil.Must(t, err)
			if books[0].Status != "异常" || !strings.Contains(books[0].Summary, "第2章") {
				t.Error("书架未定位损坏章节")
			}
			if _, err = a.ReadChapter(p, c[1]); err == nil {
				t.Error("损坏的章节仍可打开")
			}
			if text, err := creation.RangeText(a.Creation, p, c[0], c[1], false); err == nil || text != "" {
				t.Error("仍可导出残缺正文")
			}
			text, err := creation.RangeText(a.Creation, p, c[0], c[0], false)
			testutil.Must(t, err)
			if !strings.Contains(text, "雨 🌧") {
				t.Fatal("未能单独导出完好章节")
			}
			text, err = shared.RescueText(a.Shared, p)
			testutil.Must(t, err)
			if !strings.Contains(text, "【正文") || !strings.Contains(text, "雨 🌧") {
				t.Error("抢救副本未标明异常或丢失正常正文")
			}
			if strings.Contains(raw, "可读段落") && !strings.Contains(text, "可读段落") {
				t.Error("坏段落导致同章其他文字丢失")
			}
			if _, err = a.SaveDraft(p, c[1], 0, []store.Block{{ID: "new", Text: "覆盖"}}, store.NewID()); err == nil {
				t.Error("覆盖了损坏的章节")
			}
		})
	}
}

func TestStorageFailure(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	p, e := a.CreateProject(creation.Project{Title: "故障演练", Mode: "长篇"})
	testutil.Must(t, e)
	db, e := a.Store.Project(p.ID)
	testutil.Must(t, e)
	other, e := store.Database(filepath.Join(a.Store.Root, p.ID+".db"), false)
	testutil.Must(t, e)
	defer other.Close()
	_, e = db.Exec("PRAGMA busy_timeout=5")
	testutil.Must(t, e)
	_, e = other.Exec("BEGIN IMMEDIATE")
	testutil.Must(t, e)
	blocks := []store.Block{{ID: store.NewID(), Text: strings.Repeat("水", 100000)}}
	save := func() { _, e = a.SaveDraft(p.ID, p.LastID, 0, blocks, "重试") }
	save()
	if e == nil || !strings.Contains(e.Error(), "DB_BUSY") {
		t.Fatalf("写锁 %v", e)
	}
	_, e = other.Exec("ROLLBACK")
	testutil.Must(t, e)
	_, e = db.Exec("PRAGMA max_page_count=1")
	testutil.Must(t, e)
	save()
	if e == nil || !strings.Contains(e.Error(), "DISK_FULL") {
		t.Fatalf("空间 %v", e)
	}
	_, e = db.Exec("PRAGMA max_page_count=10000")
	testutil.Must(t, e)
	save()
	testutil.Must(t, e)
	c, e := a.ReadChapter(p.ID, p.LastID)
	testutil.Must(t, e)
	if c.Version != 1 || c.Blocks[0] != blocks[0] {
		t.Fatal("失败后重试丢稿")
	}
}

func TestHeadingInProse(t *testing.T) {
	text := "第一章 起风\r\n第二章的故事还没写完。\n第二回合才开始。\n第２章：靠岸\n她回来了。\nChapter 3\n归航"
	s, b, err := creation.SplitText(text, true)
	testutil.Must(t, err)
	if len(s) != 3 || len(b[0]) != 2 || b[0][0].Text != "第二章的故事还没写完。" || s[1].Title != "第２章：靠岸" {
		t.Fatal(s, b)
	}
}

func TestShelfEditTime(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	db, err := a.Store.Project(p)
	testutil.Must(t, err)
	const old = "2000-01-01 00:00:00"
	for _, field := range []string{"目录", "规划", "人物", "调序", "读取", "失败"} {
		_, err = db.Exec("UPDATE project_meta SET edited=?,last_id=?", old, c[0])
		testutil.Must(t, err)
		switch field {
		case "目录":
			_, err = a.SaveSection(p, creation.Section{ID: c[1], Title: "新标题", Outline: "新章纲"})
		case "规划":
			err = a.SavePlan(p, "总纲", "夜航")
		case "人物":
			_, err = a.SaveCharacter(p, store.StoryEntry{Name: "行者", From: c[1]})
		case "调序":
			_, err = a.MoveSection(p, c[1], -1)
		case "读取":
			_, err = a.ListSections(p)
		case "失败":
			if _, e := a.SaveSection(p, creation.Section{Title: "新章", Before: "不存在"}); e == nil {
				t.Fatal("插入应失败")
			}
		}
		testutil.Must(t, err)
		book, err := a.OpenProject(p)
		testutil.Must(t, err)
		if (book.Edited == old) != (field == "读取" || field == "失败") || book.LastID != c[0] {
			t.Error(field, book.Edited, book.LastID)
		}
	}
}

func TestBookHeading(t *testing.T) {
	for _, head := range []string{"\n　\n", "\ufeff\r\n# 雾港\r\n\r\n"} {
		s, b, err := creation.SplitText(head+"## 第一章\n风\n### 往事\n## 第二章\n雨", true)
		testutil.Must(t, err)
		if len(s) != 2 || s[0].Title != "第一章" || s[1].Title != "第二章" || len(b[0]) != 2 || b[0][1].Text != "### 往事" {
			t.Error(s, b)
		}
	}
	s, b, err := creation.SplitText("# 第一章\n## 场景一\n夜\n# 第二章\n雨", true)
	testutil.Must(t, err)
	if len(s) != 2 || b[0][0].Text != "## 场景一" {
		t.Fatal("一级章节误识别为书名", s, b)
	}
	s, _, err = creation.SplitText("# 第一章\n## 场景一\n夜\n## 场景二\n雨", true)
	testutil.Must(t, err)
	if len(s) != 1 || s[0].Title != "第一章" {
		t.Fatal("丢失单章手稿的章名", s)
	}
}

func TestMarkdownRoundTrip(t *testing.T) {
	a, p, c := testutil.StoryFixture(t, 2)
	blocks := []store.Block{{ID: "a", Text: "他读出了纸条上的字。"}, {ID: "b"}, {ID: "c", Text: "第二章：你真的要走吗？"}, {ID: "scene", Text: "### 三年前"}, {ID: "d"}}
	_, err := a.SaveDraft(p, c[0], 0, blocks, store.NewID())
	testutil.Must(t, err)
	original, err := creation.RangeText(a.Creation, p, c[0], c[1], true)
	testutil.Must(t, err)
	text := original
	for range 2 {
		book, err := a.CommitImport(creation.Project{Title: "副本", Mode: "长篇"}, strings.ReplaceAll(text, "\n", "\r\n"), true)
		testutil.Must(t, err)
		rows, err := a.ListSections(book.ID)
		testutil.Must(t, err)
		if len(rows) != 2 || rows[0].Title != "第一章" {
			t.Fatal(rows)
		}
		text, err = creation.RangeText(a.Creation, book.ID, rows[0].ID, rows[1].ID, true)
		testutil.Must(t, err)
		if text != original {
			t.Fatalf("原稿 %q，重新导出 %q", original, text)
		}
	}
	_, raw, err := creation.SplitText(original, false)
	testutil.Must(t, err)
	if raw[0][0].Text != "## 第一章" {
		t.Fatal("不分章时应保留标题原文")
	}
}

func TestPurgeAfterExternalEdit(t *testing.T) {
	a, p, _ := testutil.StoryFixture(t, 1)
	a.CloseProject()
	testutil.Must(t, a.SetProjectStatus(p, "回收站"))
	impact, err := a.PreviewImpact(p)
	testutil.Must(t, err)
	other, err := store.Database(filepath.Join(a.Store.Root, p+".db"), false)
	testutil.Must(t, err)
	_, err = other.Exec("UPDATE project_meta SET summary='另一个连接的修改'")
	testutil.Must(t, other.Close())
	testutil.Must(t, err)
	if a.PurgeProject(p, impact.Title, impact.Token) == nil {
		t.Fatal("修改后旧确认仍可删除")
	}
	book, err := creation.Metadata(a.Creation, p)
	testutil.Must(t, err)
	if book.Summary != "另一个连接的修改" {
		t.Fatal(book)
	}
	impact, err = a.PreviewImpact(p)
	testutil.Must(t, err)
	testutil.Must(t, a.PurgeProject(p, impact.Title, impact.Token))
}

func TestDirectoryAndPurge(t *testing.T) {
	a, e := desktop.Open(t.TempDir())
	testutil.Must(t, e)
	defer desktop.Close(a)
	b, e := a.CreateProject(creation.Project{Title: "海", Mode: "中长篇"})
	testutil.Must(t, e)
	if _, e = a.SaveSection(b.ID, creation.Section{Title: "错误", Volume: "甲//乙"}); e == nil {
		t.Fatal("非法层级")
	}
	end, e := a.SaveSection(b.ID, creation.Section{Title: "尾声", Volume: "终章"})
	testutil.Must(t, e)
	mid, e := a.SaveSection(b.ID, creation.Section{Title: "海岸", Volume: " 上卷 / 初识 ", Before: end.ID})
	testutil.Must(t, e)
	if mid.Volume != "上卷/初识" {
		t.Fatal(mid)
	}
	data, e := creation.RangeText(a.Creation, b.ID, mid.ID, end.ID, true)
	testutil.Must(t, e)
	if !strings.Contains(data, "## 海岸") || !strings.Contains(data, "## 尾声") || strings.Contains(data, "第一章") {
		t.Fatal(data)
	}
	if _, e = creation.RangeText(a.Creation, b.ID, end.ID, mid.ID, false); e == nil {
		t.Fatal("倒序范围")
	}
	ar, e := shared.BuildArchive(a.Shared, b.ID)
	testutil.Must(t, e)
	verified, e := shared.VerifyRestore(ar)
	testutil.Must(t, e)
	if !strings.Contains(verified.Title, "海") {
		t.Fatal(verified)
	}
	a.CloseProject()
	testutil.Must(t, a.SetProjectStatus(b.ID, "回收站"))
	impact, e := a.PreviewImpact(b.ID)
	testutil.Must(t, e)
	if impact.Chapters != 3 {
		t.Fatal(impact)
	}
	testutil.Must(t, a.SetProjectStatus(b.ID, "在写"))
	testutil.Must(t, a.SetProjectStatus(b.ID, "回收站"))
	if a.PurgeProject(b.ID, b.Title, impact.Token) == nil {
		t.Fatal("复用旧凭据")
	}
	impact, e = a.PreviewImpact(b.ID)
	testutil.Must(t, e)
	a.Creation.Impact.Expires = time.Now().Add(-time.Second)
	if a.PurgeProject(b.ID, b.Title, impact.Token) == nil {
		t.Fatal("过期凭据")
	}
	impact, e = a.PreviewImpact(b.ID)
	testutil.Must(t, e)
	testutil.Must(t, a.PurgeProject(b.ID, b.Title, impact.Token))
	if a.PurgeProject(b.ID, b.Title, impact.Token) == nil {
		t.Fatal("重复删除")
	}
}
