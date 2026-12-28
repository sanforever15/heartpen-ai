package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows/registry"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type CatalogEntry struct {
	ID      string          `json:"id"`
	Title   string          `json:"title"`
	Author  string          `json:"author"`
	Edition string          `json:"edition"`
	Origin  string          `json:"origin"`
	Star    bool            `json:"star"`
	Sources []LibrarySource `json:"sources"`
}
type CatalogResult struct {
	Entries []CatalogEntry `json:"entries"`
	Warning string         `json:"warning"`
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
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Chapters  []string    `json:"chapters"`
	Revision  string      `json:"revision"`
	Grant     SourceGrant `json:"grant"`
	Available bool        `json:"available"`
	Revoked   string      `json:"revoked"`
	Notes     int         `json:"notes"`
}
type LibraryNote struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Evidence string `json:"evidence"`
	Revision string `json:"revision"`
}

const librarySchema = `CREATE TABLE IF NOT EXISTS catalog_entries(id TEXT PRIMARY KEY,title TEXT,author TEXT,edition TEXT,origin TEXT,star INTEGER);
 CREATE TABLE IF NOT EXISTS sources(id TEXT PRIMARY KEY,entry_id TEXT REFERENCES catalog_entries(id),name TEXT,chapters TEXT,body TEXT);
 CREATE TABLE IF NOT EXISTS grants(source_id TEXT PRIMARY KEY REFERENCES sources(id),revision TEXT,rights TEXT,revoked TEXT DEFAULT '');
 CREATE TABLE IF NOT EXISTS notes(id TEXT PRIMARY KEY,title TEXT,body TEXT,evidence TEXT);
 CREATE TABLE IF NOT EXISTS note_sources(note_id TEXT REFERENCES notes(id),source_id TEXT REFERENCES sources(id),PRIMARY KEY(note_id,source_id));`

func (a *App) libraryDB(book string) (*sql.DB, error) {
	if book == "" || book != a.activeProject() {
		return nil, errors.New("请先打开当前作品")
	}
	return a.project(book)
}

func (a *App) SearchCatalog(book, q string, online bool) (CatalogResult, error) {
	result := CatalogResult{Entries: []CatalogEntry{}}
	q = strings.TrimSpace(q)
	if len(q) > 500 {
		return result, errors.New("检索词过长")
	}
	db, err := a.libraryDB(book)
	if err != nil {
		return result, err
	}
	terms, err := json.Marshal(strings.Fields(q))
	if err != nil {
		return result, err
	}
	rows, err := db.Query(`SELECT id,title,author,edition,origin,star FROM catalog_entries WHERE NOT EXISTS (
		SELECT 1 FROM json_each(?) term WHERE instr(lower(title||' '||author||' '||edition||' '||origin),lower(term.value))=0
	) ORDER BY star DESC,rowid DESC`, string(terms))
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var e CatalogEntry
		if err = rows.Scan(&e.ID, &e.Title, &e.Author, &e.Edition, &e.Origin, &e.Star); err != nil {
			return result, err
		}
		result.Entries = append(result.Entries, e)
	}
	if err = rows.Err(); err != nil {
		return result, err
	}
	if !online || q == "" {
		return result, nil
	}
	if a.offline() {
		result.Warning = "纯离线模式，仅显示本地书单"
		return result, nil
	}
	client := http.Client{Transport: &http.Transport{Proxy: catalogProxy, DisableKeepAlives: true}, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	result.searchOnline(a.ctx, &client, q)
	return result, nil
}

func (result *CatalogResult) searchOnline(ctx context.Context, client *http.Client, q string) {
	sites := []struct {
		name, endpoint string
		entries        []CatalogEntry
		err            error
	}{
		{name: "Open Library", endpoint: "https://openlibrary.org/search.json?fields=title,author_name,first_publish_year,key&limit=15&q="},
		{name: "Apple Books", endpoint: "https://itunes.apple.com/search?media=ebook&entity=ebook&country=us&limit=15&term="},
		{name: "中文维基文库", endpoint: "https://zh.wikisource.org/w/api.php?action=query&format=json&list=search&srnamespace=0&srlimit=10&srsearch="},
	}
	var wg sync.WaitGroup
	for i := range sites {
		site := &sites[i]
		wg.Go(func() {
			site.entries, site.err = queryCatalog(ctx, client, site.name, site.endpoint+url.QueryEscape(q))
		})
	}
	wg.Wait()
	var warnings []string
	for _, site := range sites {
		if site.err != nil {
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

func queryCatalog(ctx context.Context, client *http.Client, site, endpoint string) ([]CatalogEntry, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	entries, err := fetchCatalog(ctx, client, site, endpoint)
	// 仅对公开书目 GET 的断流重试一次，保留原代理、证书校验和总时限。
	if ctx.Err() == nil && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)) {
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

func (a *App) OpenCatalogSite(site, q string) error {
	base := map[string]string{"起点": "https://www.qidian.com/search?kw=", "番茄": "https://fanqienovel.com/search?keyword=", "晋江": "https://www.jjwxc.net/", "Open Library": "https://openlibrary.org/search?q="}[site]
	if base == "" || len(q) > 500 || a.offline() {
		return errors.New("无法打开站外链接，请检查网络许可")
	}
	if site == "晋江" {
		q = ""
	}
	runtime.BrowserOpenURL(a.ctx, base+url.QueryEscape(q))
	return nil
}

func (a *App) editLibrary(book string) (*sql.Tx, error) {
	db, err := a.libraryDB(book)
	if err != nil {
		return nil, err
	}
	return beginEdit(db)
}

func (a *App) SaveBookmark(book string, e CatalogEntry) (string, error) {
	tx, err := a.editLibrary(book)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if e.ID != "" {
		if err = libraryChanged(tx.Exec("UPDATE catalog_entries SET star=? WHERE id=?", e.Star, e.ID)); err != nil {
			return "", err
		}
		return e.ID, tx.Commit()
	}
	e.Title = strings.TrimSpace(e.Title)
	if e.Title == "" || len(e.Title)+len(e.Edition)+len(e.Author) > 2000 {
		return "", errors.New("请填写有效的书名、作者和版本")
	}
	if e.Origin != "Open Library" && e.Origin != "Apple Books" && e.Origin != "中文维基文库" {
		e.Origin = "本地书单"
	}
	id := newID()
	if _, err = tx.Exec("INSERT INTO catalog_entries VALUES(?,?,?,?,?,?)", id, e.Title, e.Author, e.Edition, e.Origin, e.Star); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func (a *App) GetCatalogEntry(book, id string) (CatalogEntry, error) {
	var e CatalogEntry
	db, err := a.libraryDB(book)
	if err != nil {
		return e, err
	}
	err = db.QueryRow("SELECT id,title,author,edition,origin,star FROM catalog_entries WHERE id=?", id).Scan(&e.ID, &e.Title, &e.Author, &e.Edition, &e.Origin, &e.Star)
	if err != nil {
		return e, err
	}
	e.Sources = []LibrarySource{}
	rows, err := db.Query(`SELECT s.id,s.name,s.chapters,g.revision,g.rights,g.revoked,(SELECT count(*) FROM note_sources WHERE source_id=s.id)
 FROM sources s JOIN grants g ON g.source_id=s.id WHERE s.entry_id=? ORDER BY s.rowid DESC`, id)
	if err != nil {
		return e, err
	}
	defer rows.Close()
	for rows.Next() {
		var s LibrarySource
		var chapters, rights []byte
		if err = rows.Scan(&s.ID, &s.Name, &chapters, &s.Revision, &rights, &s.Revoked, &s.Notes); err != nil {
			return e, err
		}
		if err = json.Unmarshal(rights, &s.Grant); err != nil {
			return e, err
		}
		s.Available = s.Revoked == "" && s.Grant.Local && s.Grant.valid()
		if s.Available {
			if err = json.Unmarshal(chapters, &s.Chapters); err != nil {
				return e, err
			}
		}
		e.Sources = append(e.Sources, s)
	}
	return e, rows.Err()
}

func (g SourceGrant) valid() bool {
	if g.SendChapter && strings.TrimSpace(g.Destination) == "" {
		return false
	}
	if strings.TrimSpace(g.Holder) == "" || strings.TrimSpace(g.Basis) == "" || len(g.Holder)+len(g.Basis)+len(g.Destination) > 4096 {
		return false
	}
	if g.Expires == "" {
		return true
	}
	_, err := time.Parse(time.DateOnly, g.Expires)
	return err == nil && g.Expires >= time.Now().Format(time.DateOnly)
}

var chapterHeader = regexp.MustCompile(`^(?:#{1,6}\s+|第[〇零一二三四五六七八九十百千万两0-9０-９]+[章节回卷部]|(?i:chapter)\s+\d)`)

func splitLibrary(text string) ([]string, [][]string) {
	var titles []string
	var chapters [][]string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) <= 320 && chapterHeader.MatchString(line) {
			titles = append(titles, line)
			chapters = append(chapters, []string{})
			continue
		}
		if len(titles) == 0 {
			titles = []string{"正文"}
			chapters = [][]string{{}}
		}
		i := len(titles) - 1
		chapters[i] = append(chapters[i], line)
	}
	return titles, chapters
}

func (a *App) AttachSource(book, entry, name, text string, g SourceGrant) (string, error) {
	if !g.valid() || !g.Local {
		return "", errors.New("请提供有效权利说明并允许本地处理")
	}
	if strings.TrimSpace(name) == "" || len(name) > 512 || len(text) > 8<<20 || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", errors.New("仅支持 8 MiB 以内的 UTF-8 纯文本")
	}
	titles, chapters := splitLibrary(text)
	if len(titles) == 0 || len(titles) > 10000 {
		return "", errors.New("请导入包含 1 到 10000 章的文本")
	}
	tx, err := a.editLibrary(book)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	id := newID()
	names, _ := json.Marshal(titles)
	body, _ := json.Marshal(chapters)
	rights, _ := json.Marshal(g)
	res, err := tx.Exec("INSERT INTO sources SELECT ?,id,?,?,? FROM catalog_entries WHERE id=?", id, name, string(names), string(body), entry)
	if err = libraryChanged(res, err); err != nil {
		return "", err
	}
	if _, err = tx.Exec("INSERT INTO grants(source_id,revision,rights) VALUES(?,?,?)", id, newID(), string(rights)); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func libraryChanged(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.New("资料或授权已变更，请刷新")
	}
	return nil
}

func (a *App) UpdateGrant(book, source, revision string, g SourceGrant) error {
	a.models.Lock()
	defer a.models.Unlock()
	if !g.valid() {
		return errors.New("请检查权利说明和许可期限")
	}
	tx, err := a.editLibrary(book)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rights, _ := json.Marshal(g)
	if err = libraryChanged(tx.Exec("UPDATE grants SET revision=?,rights=? WHERE source_id=? AND revision=? AND revoked=''", newID(), string(rights), source, revision)); err != nil {
		return err
	}
	if err = tx.Commit(); err == nil {
		a.invalidateLibrary(book, source, revision)
	}
	return err
}

type RevokeImpact struct {
	Token string `json:"token"`
	Notes int    `json:"notes"`
}

func (a *App) PreviewRevokeGrant(book, source, revision string) (impact RevokeImpact, err error) {
	db, err := a.libraryDB(book)
	if err != nil {
		return
	}
	tx, err := db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	err = tx.QueryRow(`SELECT (SELECT count(*) FROM note_sources WHERE source_id=?) FROM grants WHERE source_id=? AND revision=? AND revoked=''`, source, source, revision).Scan(&impact.Notes)
	if err == sql.ErrNoRows {
		return impact, errors.New("授权已变更，请刷新")
	}
	if err != nil {
		return
	}
	impact.Token, err = a.confirmation.issue(tx, "撤权", book, source, revision)
	return
}

func (a *App) RevokeGrant(book, source, revision, token string) error {
	a.models.Lock()
	defer a.models.Unlock()
	tx, err := a.editLibrary(book)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = a.confirmation.consume(tx, token, "撤权", book, source, revision); err != nil {
		return err
	}
	err = libraryChanged(tx.Exec("UPDATE grants SET revision=?,revoked=? WHERE source_id=? AND revision=? AND revoked=''", newID(), time.Now().Format(time.RFC3339), source, revision))
	if err != nil {
		return err
	}
	for _, query := range []string{
		"UPDATE sources SET chapters='[]',body='[]' WHERE id=?",
		"DELETE FROM note_sources WHERE note_id IN (SELECT note_id FROM note_sources WHERE source_id=?)",
	} {
		if _, err = tx.Exec(query, source); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("DELETE FROM notes WHERE NOT EXISTS(SELECT 1 FROM note_sources WHERE note_id=notes.id)"); err != nil {
		return err
	}
	if err = tx.Commit(); err == nil {
		a.invalidateLibrary(book, source, revision)
	}
	return err
}

func (a *App) invalidateLibrary(book, source, revision string) {
	a.clearAnalysis(source)
	for id, v := range a.models.previews {
		if v.Request.ProjectID == book && strings.Contains(v.Prompt, revision) {
			delete(a.models.previews, id)
		}
	}
}
