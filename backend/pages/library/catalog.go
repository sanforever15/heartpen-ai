package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unsafe"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"heartpen-ai/internal/store"
	"heartpen-ai/pages/models"
)

type Library struct {
	Store   *store.State
	Models  *models.Models
	jobs    libraryJobs
	cacheMu sync.Mutex
	cache   []catalogPage
	query   catalogQuery
}

type catalogQuery struct {
	id, book, text string
	ctx            context.Context
	cancel         context.CancelFunc
}

type catalogPage struct {
	book, query string
	entries     []CatalogEntry
}

type CatalogEntry struct {
	SourceCount    int             `json:"sourceCount"`
	AvailableCount int             `json:"availableCount"`
	ReviewCount    int             `json:"reviewCount"`
	CachedAt       string          `json:"cachedAt,omitempty"`
	ID             string          `json:"id"`
	Title          string          `json:"title"`
	Author         string          `json:"author"`
	Edition        string          `json:"edition"`
	Origin         string          `json:"origin"`
	Star           bool            `json:"star"`
	Sources        []LibrarySource `json:"sources"`
}

type CatalogResult struct {
	Entries []CatalogEntry `json:"entries"`
	Warning string         `json:"warning"`
	Failed  []string       `json:"failed,omitempty"`
}

type SourceGrant struct {
	Holder      string `json:"holder"`
	Basis       string `json:"basis"`
	Local       bool   `json:"local"`
	Destination string `json:"destination"`
	SendChapter bool   `json:"sendChapter"`
	Expires     string `json:"expires"`
	Export      bool   `json:"export"`
	Training    bool   `json:"training"`
}

type LibrarySource struct {
	ID        string                   `json:"id"`
	Name      string                   `json:"name"`
	Chapters  []string                 `json:"chapters"`
	Revision  string                   `json:"revision"`
	Grant     SourceGrant              `json:"grant"`
	Available bool                     `json:"available"`
	Revoked   string                   `json:"revoked"`
	Notes     int                      `json:"notes"`
	Reviews   map[string]ReviewSummary `json:"reviews"`
}

type LibraryNote struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Evidence string `json:"evidence"`
	Revision string `json:"revision"`
}

func LibraryDB(a *Library, book string) (*sql.DB, error) {
	if book == "" || book != a.Store.ActiveProject() {
		return nil, errors.New("请先打开当前作品")
	}
	return a.Store.Project(book)
}

// 一次读取 Windows 常用汉字和扩展 A 区的简体映射，避免逐卡转换 UTF-16。
const firstHan = 0x3400

var simplified = func() []uint16 {
	src := make([]uint16, 0xa000-firstHan)
	for i := range src {
		src[i] = uint16(firstHan + i)
	}
	const zhCN, simplifiedChinese = 0x0804, 0x02000000
	dst := make([]uint16, len(src))
	n, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("LCMapStringW").Call(zhCN, simplifiedChinese,
		uintptr(unsafe.Pointer(&src[0])), uintptr(len(src)), uintptr(unsafe.Pointer(&dst[0])), uintptr(len(dst)))
	if n != uintptr(len(src)) {
		return src
	}
	return dst
}()

func searchKey(text string) string {
	return strings.Map(func(r rune) rune {
		if i := int(r) - firstHan; i >= 0 && i < len(simplified) {
			return rune(simplified[i])
		}
		return unicode.ToLower(r)
	}, text)
}

func matchesTerms(terms []string, fields ...string) bool {
	if len(terms) == 0 {
		return true
	}
	key := searchKey(strings.Join(fields, " "))
	for _, term := range terms {
		if !strings.Contains(key, term) {
			return false
		}
	}
	return true
}

func (a *Library) SearchCatalog(book, q string, online bool) (CatalogResult, error) {
	result := CatalogResult{Entries: []CatalogEntry{}}
	q = strings.TrimSpace(q)
	if len(q) > 500 {
		return result, errors.New("检索词过长")
	}
	db, err := LibraryDB(a, book)
	if err != nil {
		return result, err
	}
	terms := strings.Fields(searchKey(q))
	kind, err := reviewKindColumn(db)
	if err != nil {
		return result, err
	}
	count := "0"
	if kind != "" {
		count = "(SELECT count(*) FROM library_reviews WHERE source=s.id AND revision=g.revision)"
	}
	today := LibraryToday()
	rows, err := db.Query(`SELECT e.id,title,author,edition,origin,star,count(g.source_id),count(*) FILTER (WHERE `+LocalRights+`),
	coalesce(sum(`+count+`) FILTER (WHERE `+LocalRights+`),0)
	FROM catalog_entries e LEFT JOIN sources s ON s.entry_id=e.id LEFT JOIN grants g ON g.source_id=s.id AND g.revoked=''
	GROUP BY e.id ORDER BY star DESC,e.rowid DESC`, today, today)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var e CatalogEntry
		if err = rows.Scan(&e.ID, &e.Title, &e.Author, &e.Edition, &e.Origin, &e.Star, &e.SourceCount, &e.AvailableCount, &e.ReviewCount); err != nil {
			return result, err
		}
		if matchesTerms(terms, e.Title, e.Author, e.Edition, e.Origin) {
			result.Entries = append(result.Entries, e)
		}
	}
	if err = rows.Err(); err != nil {
		return result, err
	}
	if q == "" {
		return result, nil
	}
	if online && a.Store.Offline() {
		result.Warning = "纯离线模式，仅显示本地书单和本次运行的缓存"
		online = false
	}
	if online {
		id, err := a.BeginCatalog(book, q)
		if err != nil {
			return result, err
		}
		defer a.CancelCatalog(id)
		return a.fetchSources(id, result)
	}
	a.mergeCatalog(book, q, &result, false)
	return result, nil
}

// ponytail: 内存只保留最近十组书目，跨次启动需要的书目由作者收藏。
func (a *Library) mergeCatalog(book, q string, result *CatalogResult, online bool, only ...string) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	page := catalogPage{book: book, query: q}
	for i, old := range a.cache {
		if old.book == book && old.query == q {
			page = old
			a.cache = slices.Delete(a.cache, i, i+1)
			break
		}
	}
	// 成功返回空列表也应替换旧结果。重试时不返回其他来源的条目。
	requested := func(site string) bool { return len(only) == 0 || slices.Contains(only, site) }
	if online {
		page.entries = slices.DeleteFunc(page.entries, func(e CatalogEntry) bool { return requested(e.Origin) && !slices.Contains(result.Failed, e.Origin) })
	}
	fresh := len(result.Entries)
	for _, e := range page.entries {
		if requested(e.Origin) {
			result.Entries = append(result.Entries, e)
		}
	}
	if online {
		now := time.Now().Format("2006-01-02 15:04")
		for _, e := range result.Entries[:fresh] {
			if e.ID != "" {
				continue
			}
			e.CachedAt = now
			page.entries = append(page.entries, e)
		}
	}
	if len(page.entries) > 0 {
		if len(a.cache) == 10 {
			a.cache = slices.Delete(a.cache, 0, 1)
		}
		a.cache = append(a.cache, page)
	}
}

func catalogClient() *http.Client {
	return &http.Client{Transport: &http.Transport{Proxy: catalogProxy, DisableKeepAlives: true}, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (a *Library) RetryCatalog(book, q string, failed []string) (CatalogResult, error) {
	result := CatalogResult{Entries: []CatalogEntry{}}
	q = strings.TrimSpace(q)
	if _, err := LibraryDB(a, book); err != nil {
		return result, err
	}
	if a.Store.Offline() || q == "" || len(q) > 500 || len(failed) == 0 || len(failed) > 3 {
		return result, errors.New("请检查联网设置、检索词和待重试来源")
	}
	for _, site := range failed {
		if !catalogOrigin(site) {
			return result, errors.New("未知书目来源")
		}
	}
	id, err := a.BeginCatalog(book, q)
	if err != nil {
		return result, err
	}
	defer a.CancelCatalog(id)
	return a.fetchSources(id, result, failed...)
}

// 单窗口一次只查一个检索词，三个来源共用取消信号。
func (a *Library) BeginCatalog(book, q string) (string, error) {
	q = strings.TrimSpace(q)
	a.jobs.Lock()
	defer a.jobs.Unlock()
	if q == "" || len(q) > 500 || a.jobs.stopped || book == "" || book != a.Store.ActiveProject() || a.Store.Offline() {
		return "", errors.New("请检查当前作品、联网设置和检索词")
	}
	if a.query.cancel != nil {
		a.query.cancel()
	}
	ctx, cancel := context.WithTimeout(a.Store.Ctx, 15*time.Second)
	a.query = catalogQuery{id: store.NewID(), book: book, text: q, ctx: ctx, cancel: cancel}
	return a.query.id, nil
}

func (a *Library) CancelCatalog(id string) {
	a.jobs.Lock()
	defer a.jobs.Unlock()
	if a.query.cancel != nil && (id == "" || a.query.id == id) {
		a.query.cancel()
		a.query = catalogQuery{}
	}
}

func (a *Library) CatalogSource(id, site string) (CatalogResult, error) {
	if !catalogOrigin(site) {
		return CatalogResult{}, errors.New("未知书目来源")
	}
	return a.fetchSources(id, CatalogResult{Entries: []CatalogEntry{}}, site)
}

func (a *Library) fetchSources(id string, result CatalogResult, sites ...string) (CatalogResult, error) {
	a.jobs.Lock()
	job := a.query
	a.jobs.Unlock()
	if id == "" || id != job.id || job.ctx.Err() != nil || job.book != a.Store.ActiveProject() || a.Store.Offline() {
		return result, errors.New("书目查询已停止")
	}
	result.SearchOnline(job.ctx, catalogClient(), job.text, sites...)
	a.jobs.Lock()
	defer a.jobs.Unlock()
	if a.query.id != id || job.ctx.Err() != nil || a.Store.ActiveProject() != job.book || a.Store.Offline() {
		return CatalogResult{}, errors.New("书目查询已停止")
	}
	a.mergeCatalog(job.book, job.text, &result, true, sites...)
	return result, nil
}

func catalogOrigin(site string) bool {
	return site == "Open Library" || site == "Apple Books" || site == "中文维基文库"
}

const wikiSearch = "https://zh.wikisource.org/w/api.php?action=query&format=json&list=search&srnamespace=0&srlimit=10&srsearch="
const wikiTitles = "https://api.wikimedia.org/core/v1/wikisource/zh/search/title?limit=10&q="

func (result *CatalogResult) SearchOnline(ctx context.Context, client *http.Client, q string, only ...string) {
	result.Failed = nil
	sites := []struct {
		name, endpoint string
		entries        []CatalogEntry
		err            error
	}{
		{name: "Open Library", endpoint: "https://openlibrary.org/search.json?fields=title,author_name,first_publish_year,key&limit=15&q="},
		{name: "Apple Books", endpoint: "https://itunes.apple.com/search?media=ebook&entity=ebook&country=us&limit=15&term="},
		{name: "中文维基文库", endpoint: wikiSearch},
	}
	var wg sync.WaitGroup
	for i := range sites {
		site := &sites[i]
		if len(only) > 0 && !slices.Contains(only, site.name) {
			continue
		}
		wg.Go(func() {
			site.entries, site.err = QueryCatalog(ctx, client, site.name, site.endpoint+url.QueryEscape(q))
		})
	}
	wg.Wait()
	var warnings []string
	for _, site := range sites {
		if site.err != nil {
			result.Failed = append(result.Failed, site.name)
			reason := "暂不可用"
			if errors.Is(site.err, context.DeadlineExceeded) {
				reason = "连接超时，请稍后重试"
			}
			if errors.Is(site.err, io.EOF) || errors.Is(site.err, io.ErrUnexpectedEOF) {
				reason = "连接中断，请检查网络或代理后重试"
			}
			warnings = append(warnings, site.name+" "+reason)
			continue
		}
		result.Entries = append(result.Entries, site.entries...)
	}
	result.Warning = strings.Join(warnings, "；")
}

// 只对公开目录查询采用 Windows 已启用的本机 HTTP 代理。
func catalogProxy(req *http.Request) (*url.URL, error) {
	if p, err := http.ProxyFromEnvironment(req); p != nil || err != nil {
		return p, err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return nil, nil
	}
	defer k.Close()
	if enabled, _, _ := k.GetIntegerValue("ProxyEnable"); enabled != 1 {
		return nil, nil
	}
	server, _, _ := k.GetStringValue("ProxyServer")
	for _, item := range strings.Split(server, ";") {
		protocol, address, ok := strings.Cut(strings.TrimSpace(item), "=")
		if !ok {
			address = protocol
		} else if protocol != "https" {
			continue
		}
		u, e := url.Parse("http://" + strings.TrimPrefix(address, "http://"))
		if e == nil && u.User == nil && u.Port() != "" && net.ParseIP(u.Hostname()).IsLoopback() {
			return u, nil
		}
	}
	return nil, nil
}

func QueryCatalog(ctx context.Context, client *http.Client, site, endpoint string) ([]CatalogEntry, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	first := ctx
	term, wiki := strings.CutPrefix(endpoint, wikiSearch)
	if wiki {
		// 为同一文库的官方标题检索预留时间，沿用原代理和证书校验。
		var stop context.CancelFunc
		first, stop = context.WithTimeout(ctx, 5*time.Second)
		defer stop()
	}
	entries, err := fetchCatalog(first, client, site, endpoint)
	if err == nil || ctx.Err() != nil {
		return entries, err
	}
	interrupted := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
	if wiki && (interrupted || errors.Is(first.Err(), context.DeadlineExceeded)) {
		return fetchCatalog(ctx, client, site, wikiTitles+term)
	}
	if interrupted {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(250 * time.Millisecond):
			return fetchCatalog(ctx, client, site, endpoint)
		}
	}
	return entries, err
}

func fetchCatalog(ctx context.Context, client *http.Client, site, endpoint string) ([]CatalogEntry, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "HeartPen (https://github.com/sanforever15/heartpen-ai)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("目录服务暂不可用")
	}
	var reply struct {
		Pages []struct {
			Title string
			ID    int64
		}
		Query struct {
			Search []struct {
				Title  string
				PageID int64
			}
		}
		Docs []struct {
			Title  string
			Author []string `json:"author_name"`
			Key    string
			Year   json.Number `json:"first_publish_year"`
		}
		Results []struct {
			TrackName, ArtistName, ReleaseDate string
			TrackID                            json.Number
		}
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&reply); err != nil {
		return nil, err
	}
	var entries []CatalogEntry
	add := func(title, author, edition string) {
		if strings.TrimSpace(title) != "" && len(title)+len(author)+len(edition) <= 2000 && len(entries) < 15 {
			entries = append(entries, CatalogEntry{Title: title, Author: author, Origin: site, Edition: strings.TrimSpace(edition)})
		}
	}
	switch {
	case site == "中文维基文库" && reply.Pages != nil:
		for _, page := range reply.Pages {
			if page.ID > 0 {
				add(page.Title, "", fmt.Sprintf("页面 %d", page.ID))
			}
		}
	case site == "中文维基文库" && reply.Query.Search != nil:
		for _, doc := range reply.Query.Search {
			if doc.PageID > 0 {
				add(doc.Title, "", fmt.Sprintf("页面 %d", doc.PageID))
			}
		}
	case site == "Open Library" && reply.Docs != nil:
		for _, doc := range reply.Docs {
			add(doc.Title, strings.Join(doc.Author, "、"), string(doc.Year)+" "+doc.Key)
		}
	case site == "Apple Books" && reply.Results != nil:
		for _, doc := range reply.Results {
			date, _, _ := strings.Cut(doc.ReleaseDate, "T")
			add(doc.TrackName, doc.ArtistName, date+" "+string(doc.TrackID))
		}
	default:
		return nil, errors.New("书目格式异常")
	}
	return entries, nil
}

func (a *Library) OpenCatalogSite(site, q string) error {
	base := map[string]string{"起点": "https://www.qidian.com/search?kw=", "番茄": "https://fanqienovel.com/search?keyword=", "晋江": "https://www.jjwxc.net/", "Open Library": "https://openlibrary.org/search?q="}[site]
	if base == "" || len(q) > 500 || a.Store.Offline() {
		return errors.New("无法打开站外链接，请检查网络许可")
	}
	if site == "晋江" {
		q = ""
	}
	runtime.BrowserOpenURL(a.Store.Ctx, base+url.QueryEscape(q))
	return nil
}

func (a *Library) editLibrary(book string) (*sql.Tx, error) {
	db, err := LibraryDB(a, book)
	if err != nil {
		return nil, err
	}
	return store.BeginEdit(db)
}

func (a *Library) SaveBookmark(book string, e CatalogEntry) (string, error) {
	ids, err := a.saveBookmarks(book, []CatalogEntry{e})
	if err != nil {
		return "", err
	}
	return ids[0], nil
}

func (a *Library) SaveBookmarks(book string, entries []CatalogEntry) ([]string, error) {
	if len(entries) == 0 || len(entries) > 45 {
		return nil, errors.New("请选取 1 至 45 条书目")
	}
	for i, e := range entries {
		if e.ID != "" || !catalogOrigin(e.Origin) {
			return nil, errors.New("仅可批量收藏公开书目")
		}
		entries[i].Star = true
	}
	return a.saveBookmarks(book, entries)
}

func (a *Library) saveBookmarks(book string, entries []CatalogEntry) ([]string, error) {
	tx, err := a.editLibrary(book)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ids := make([]string, len(entries))
	for i, e := range entries {
		if e.ID == "" {
			e.Title = strings.TrimSpace(e.Title)
			if e.Title == "" || len(e.Title)+len(e.Edition)+len(e.Author) > 2000 {
				return nil, errors.New("请填写有效的书名、作者和版本")
			}
			if !catalogOrigin(e.Origin) {
				e.Origin = "本地书单"
			} else {
				err = tx.QueryRow("SELECT id FROM catalog_entries WHERE origin=? AND title=? AND author=? AND edition=? ORDER BY star DESC,rowid LIMIT 1", e.Origin, e.Title, e.Author, e.Edition).Scan(&e.ID)
				if err != nil && err != sql.ErrNoRows {
					return nil, err
				}
			}
		}
		if e.ID == "" {
			e.ID = store.NewID()
			_, err = tx.Exec("INSERT INTO catalog_entries VALUES(?,?,?,?,?,?)", e.ID, e.Title, e.Author, e.Edition, e.Origin, e.Star)
		} else {
			err = libraryChanged(tx.Exec("UPDATE catalog_entries SET star=? WHERE id=?", e.Star, e.ID))
		}
		if err != nil {
			return nil, err
		}
		ids[i] = e.ID
	}
	return ids, tx.Commit()
}

// 未保存过进度的作品没有此表，0.23.10 的旧表将分析类型写在进度数据中。
func reviewKindColumn(db *sql.DB) (string, error) {
	var hasReviews, hasKind bool
	err := db.QueryRow("SELECT count(*)>0,count(*) FILTER(WHERE name='kind')>0 FROM pragma_table_info('library_reviews')").Scan(&hasReviews, &hasKind)
	if err != nil || !hasReviews {
		return "", err
	}
	if !hasKind {
		return "json_extract(data,'$.kind')", nil
	}
	return "kind", nil
}

func (a *Library) GetCatalogEntry(book, id string) (CatalogEntry, error) {
	var e CatalogEntry
	db, err := LibraryDB(a, book)
	if err != nil {
		return e, err
	}
	err = db.QueryRow("SELECT id,title,author,edition,origin,star FROM catalog_entries WHERE id=?", id).Scan(&e.ID, &e.Title, &e.Author, &e.Edition, &e.Origin, &e.Star)
	if err != nil {
		return e, err
	}
	e.Sources = []LibrarySource{}
	kind, err := reviewKindColumn(db)
	if err != nil {
		return e, err
	}
	review := "'{}'"
	if kind != "" {
		// 按本轮卡片编号排除保存进度后已入库的章节。旧版未记录失败章节，保留空值。
		review = `(WITH drafts AS MATERIALIZED (
			SELECT ` + kind + ` AS category,token,json_extract(data,'$.chapter') AS chapter,
			json_extract(data,'$.Updated') AS updated,json_extract(data,'$.Series')||'-' AS prefix,
			json_extract(data,'$.reviewed') AS checked,json_extract(data,'$.Failed') AS failed
			FROM library_reviews WHERE source=s.id AND revision=g.revision
		)
		SELECT json_group_object(category,json_object(
			'token',token,'chapter',chapter,'updated',updated,
			'saved',(SELECT count(*) FROM note_sources WHERE source_id=s.id AND note_id GLOB prefix||'*'),
			'reviewed',(SELECT count(*) FROM json_each(checked) WHERE NOT EXISTS
				(SELECT 1 FROM note_sources WHERE source_id=s.id AND note_id=prefix||value)),
			'failed',CASE WHEN failed IS NOT NULL THEN (SELECT count(*) FROM json_each(failed) WHERE NOT EXISTS
				(SELECT 1 FROM note_sources WHERE source_id=s.id AND note_id=prefix||value)) END
		)) FROM drafts)`
	}
	rows, err := db.Query(`SELECT s.id,s.name,s.chapters,g.revision,g.rights,g.revoked,(SELECT count(*) FROM note_sources WHERE source_id=s.id),`+review+`
 FROM sources s JOIN grants g ON g.source_id=s.id WHERE s.entry_id=? ORDER BY s.rowid DESC`, id)
	if err != nil {
		return e, err
	}
	defer rows.Close()
	for rows.Next() {
		var s LibrarySource
		var chapters, rights, reviews []byte
		if err = rows.Scan(&s.ID, &s.Name, &chapters, &s.Revision, &rights, &s.Revoked, &s.Notes, &reviews); err != nil {
			return e, err
		}
		if err = json.Unmarshal(rights, &s.Grant); err != nil {
			return e, err
		}
		s.Available = s.Revoked == "" && s.Grant.Local && s.Grant.valid()
		if s.Revoked == "" {
			e.SourceCount++
		}
		if s.Available {
			e.AvailableCount++
			if err = json.Unmarshal(reviews, &s.Reviews); err != nil {
				return e, err
			}
			e.ReviewCount += len(s.Reviews)
			if err = json.Unmarshal(chapters, &s.Chapters); err != nil {
				return e, err
			}
		}
		e.Sources = append(e.Sources, s)
	}
	return e, rows.Err()
}
