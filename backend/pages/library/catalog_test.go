package library

import "testing"

func TestCatalogCache(t *testing.T) {
	var a Library
	old := CatalogEntry{Title: "雾港", Origin: "Open Library"}
	other := CatalogEntry{Title: "夜航", Origin: "Apple Books"}
	first := CatalogResult{Entries: []CatalogEntry{old, other}}
	a.mergeCatalog("甲", "港", &first, true)
	if first.Entries[0].CachedAt != "" {
		t.Fatal(first)
	}
	for _, q := range [][2]string{{"乙", "港"}, {"甲", "夜"}} {
		var empty CatalogResult
		a.mergeCatalog(q[0], q[1], &empty, false)
		if len(empty.Entries) != 0 {
			t.Fatal("跨作品或检索词复用", empty)
		}
	}
	part := CatalogResult{Failed: []string{"Open Library"}}
	a.mergeCatalog("甲", "港", &part, true)
	if len(part.Entries) != 1 || part.Entries[0].CachedAt == "" || part.Entries[0].Title != "雾港" {
		t.Fatal("成功空结果须清除旧来源，失败来源应标注时间", part)
	}
	retry := CatalogResult{Entries: []CatalogEntry{{Title: "新雾港", Origin: "Open Library"}}}
	a.mergeCatalog("甲", "港", &retry, true, "Open Library")
	var local CatalogResult
	a.mergeCatalog("甲", "港", &local, false)
	if len(local.Entries) != 1 || local.Entries[0].Title != "新雾港" || local.Entries[0].CachedAt == "" {
		t.Fatal(local)
	}
}
