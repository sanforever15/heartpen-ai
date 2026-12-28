package main

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed python/worker.py
var libraryWorker string

type segmentBlock struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type segmentReply struct {
	V        int    `json:"v"`
	Job      string `json:"jobId"`
	Revision string `json:"sourceRevision"`
	Status   string `json:"status"`
	Results  []struct {
		ID        string   `json:"blockId"`
		Sentences []string `json:"sentences"`
	} `json:"results"`
}

func segmentCount(ctx context.Context, id, revision string, paras []string) (int, error) {
	if !validWorkerID.MatchString(id) || !validWorkerID.MatchString(revision) || len(paras) == 0 || len(paras) > 64 {
		return 0, errWorker
	}
	blocks := make([]segmentBlock, len(paras))
	for i, p := range paras {
		if p == "" || utf8.RuneCountInString(p) > 8192 {
			return 0, errWorker
		}
		blocks[i] = segmentBlock{strconv.Itoa(i + 1), p}
	}
	msg, _ := json.Marshal(map[string]any{"v": 1, "jobId": id, "task": "segment", "sourceRevision": revision, "blocks": blocks})
	if len(msg) >= 262144 {
		return 0, errWorker
	}
	cmd := exec.CommandContext(ctx, "python", "-I", "-S", "-X", "utf8", "-c", libraryWorker)
	// 不继承父进程凭据、作品目录或模块搜索路径。
	cmd.Dir = os.TempDir()
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot")}
	cmd.Stdin = bytes.NewReader(append(msg, '\n'))
	data, err := cmd.Output()
	if err != nil || ctx.Err() != nil || len(data) > 1<<20 || bytes.Count(data, []byte{'\n'}) != 1 {
		return 0, errWorker
	}
	var reply segmentReply
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if !bytes.HasSuffix(data, []byte{'\n'}) || !json.Valid(data) || dec.Decode(&reply) != nil || reply.V != 1 || reply.Job != id || reply.Revision != revision || reply.Status != "completed" || len(reply.Results) != len(paras) {
		return 0, errWorker
	}
	n := 0
	for i, r := range reply.Results {
		if r.ID != blocks[i].ID || strings.Join(r.Sentences, "") != paras[i] {
			return 0, errWorker
		}
		n += len(r.Sentences)
	}
	return n, nil
}

var errWorker = errors.New("Python 分句不可用")
var validWorkerID = regexp.MustCompile(`^[-a-zA-Z0-9_]{1,128}$`)
var errGrant = errors.New("资料授权不可用或已变更，请重新确认")
var analysisPatterns = map[string]*regexp.Regexp{
	"节奏":   regexp.MustCompile(`[。！？!?…]+`),
	"冲突":   regexp.MustCompile(`拒绝|反对|争执|威胁|阻止|拔剑|打断|不许|怒吼|冲突|可恶|杀|却|但是`),
	"人物入场": regexp.MustCompile(`现身|登场|出现|走进|闯入|推门|来人|身影|赶到|走来`),
	"视角":   regexp.MustCompile(`我|他|她|你|眼前|心想|看见|觉得`),
	"伏笔":   regexp.MustCompile(`原来|竟是|当初|想起|终于明白|不知为何|似曾相识|秘密|谜|预感`),
}

type ChapterAnalysis struct {
	Status   string `json:"status"`
	Chapter  string `json:"chapter"`
	Body     string `json:"body"`
	Evidence string `json:"evidence"`
	Warning  string `json:"warning"`
}

type AnalysisRun struct {
	ID string `json:"id"`
	ChapterAnalysis
	Total                  int               `json:"total"`
	Done                   int               `json:"done"`
	Results                []ChapterAnalysis `json:"results"`
	source, revision, book string
}

// ponytail: 单窗口一次只保留一个任务的候选，多窗口再按运行编号分别管理。
type libraryJobs struct {
	sync.Mutex
	wg         sync.WaitGroup
	run        AnalysisRun
	preview    ModelAnalysisPreview
	cancel     context.CancelFunc
	stopVector context.CancelFunc
	stopped    bool
}

func (a *App) clearAnalysis(source string) {
	j := &a.library
	j.Lock()
	defer j.Unlock()
	if j.stopVector != nil {
		j.stopVector()
		j.stopVector = nil
	}
	if source == "" || j.preview.run.source == source {
		j.preview = ModelAnalysisPreview{}
	}
	if source != "" && j.run.source != source {
		return
	}
	if j.cancel != nil {
		j.cancel()
	}
	j.run = AnalysisRun{}
}
func (a *App) stopLibrary() {
	j := &a.library
	j.Lock()
	j.stopped = true
	j.Unlock()
	a.clearAnalysis("")
	j.wg.Wait()
}

const localRights = `g.revoked='' AND json_extract(g.rights,'$.local')=1 AND (json_extract(g.rights,'$.expires')='' OR json_extract(g.rights,'$.expires')>=?)`

func libraryToday() string { return time.Now().Format(time.DateOnly) }
func (a *App) StartAnalysis(book, source string, chapter int, kind string, python bool) (string, error) {
	whole := chapter == -1
	if chapter < -1 || chapter >= 10000 || analysisPatterns[kind] == nil || a.activeProject() != book {
		return "", errors.New("请核对作品、章节和分析类型")
	}
	db, err := a.libraryDB(book)
	if err != nil {
		return "", err
	}
	r := AnalysisRun{ID: newID(), book: book, source: source}
	r.Status = "running"
	var title, name string
	var body, headings []byte
	path := fmt.Sprintf("$[%d]", chapter)
	if whole {
		path = "$"
	}
	err = db.QueryRow(`SELECT e.title,s.name,g.revision,s.chapters,json_extract(s.body,?) FROM sources s JOIN grants g ON s.id=g.source_id JOIN catalog_entries e ON s.entry_id=e.id WHERE s.id=? AND `+localRights, path, source, libraryToday()).Scan(&title, &name, &r.revision, &headings, &body)
	if err != nil {
		return "", errGrant
	}
	var titles []string
	var chapters [][]string
	if json.Unmarshal(headings, &titles) != nil || len(titles) == 0 || chapter >= len(titles) {
		return "", errors.New("章节不存在")
	}
	if whole {
		if json.Unmarshal(body, &chapters) != nil || len(chapters) != len(titles) {
			return "", errors.New("分章资料损坏")
		}
	} else {
		titles = titles[chapter : chapter+1]
		chapters = make([][]string, 1)
		if json.Unmarshal(body, &chapters[0]) != nil || len(chapters[0]) == 0 {
			return "", errors.New("当前章节没有可分析的段落")
		}
	}
	r.Total = len(chapters)
	j := &a.library
	j.Lock()
	defer j.Unlock()
	if j.stopped {
		return "", errors.New("程序正在退出")
	}
	if j.cancel != nil {
		j.cancel()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	j.run, j.cancel = r, cancel
	j.wg.Add(1)
	go func(r AnalysisRun) {
		defer j.wg.Done()
		defer cancel()
		for i, paras := range chapters {
			if ctx.Err() != nil || a.activeProject() != book || !r.valid(db) {
				j.discard(r.ID)
				return
			}
			r.ChapterAnalysis = ChapterAnalysis{Chapter: titles[i]}
			if len(paras) == 0 {
				r.Status = "failed"
				r.Warning = "本章没有正文，已跳过"
			} else {
				part, finish := context.WithTimeout(ctx, 30*time.Second)
				r.analyze(part, paras, kind, python, title+" · "+name)
				finish()
			}
			if ctx.Err() != nil || a.activeProject() != book || !r.valid(db) {
				j.discard(r.ID)
				return
			}
			if whole {
				r.Results = append(r.Results, r.ChapterAnalysis)
			}
			r.Done++
			j.Lock()
			if j.run.ID != r.ID || j.run.Status != "running" {
				j.Unlock()
				return
			}
			j.run.Done = r.Done
			if r.Done == r.Total {
				if whole {
					r.ChapterAnalysis = ChapterAnalysis{Status: "completed"}
				}
				j.run = r
			}
			j.Unlock()
		}
	}(r)
	return r.ID, nil
}

func (j *libraryJobs) discard(id string) {
	j.Lock()
	defer j.Unlock()
	if j.run.ID == id && j.run.Status == "running" {
		j.run = AnalysisRun{}
	}
}

func (r *AnalysisRun) analyze(ctx context.Context, paras []string, kind string, python bool, source string) {
	pattern := analysisPatterns[kind]
	words, count := 0, 0
	var density [3]int
	samples := [3]int{-1, -1, -1}
	for i, line := range paras {
		words += utf8.RuneCountInString(line)
		hits := len(pattern.FindAllStringIndex(line, -1))
		if hits > 0 {
			part := 3 * i / len(paras)
			density[part] += hits
			if samples[part] < 0 {
				samples[part] = i
			}
		}
		count += hits
		if ctx.Err() != nil {
			break
		}
	}
	r.Body = fmt.Sprintf("%s · 共 %d 段、%d 字，关键词命中 %d 处。请结合上下文核实。", kind, len(paras), words, count)
	if count == 0 {
		r.Body = kind + " · 未找到对应词，以下仅展示首段，请人工判断。"
	}
	if kind == "节奏" {
		metric := fmt.Sprintf("句末标点 %d 处", count)
		if python {
			sentences := 0
			for i := 0; i < len(paras); i += 64 {
				n, err := segmentCount(ctx, r.ID, r.revision, paras[i:min(i+64, len(paras))])
				if err != nil {
					r.Warning = "Python 分句不可用，已回退到本地统计"
					break
				}
				sentences += n
			}
			if r.Warning == "" {
				metric = fmt.Sprintf("Python 分句 %d 句", sentences)
			}
		}
		r.Body = fmt.Sprintf("节奏 · 共 %d 段、%d 字，平均每段 %.1f 字，%s。", len(paras), words, float64(words)/float64(len(paras)), metric)
	}
	if ctx.Err() != nil {
		r.Status = "failed"
		r.Body = ""
		r.Warning = "分析超时，请缩短本章后重试"
		return
	}
	if count == 0 {
		samples[0] = 0
	}
	if count > 0 && len(paras) >= 3 {
		r.Body += fmt.Sprintf(" 按段落位置统计，前段 %d 处、中段 %d 处、后段 %d 处。", density[0], density[1], density[2])
	}
	var evidence []string
	for _, index := range samples {
		if index < 0 {
			continue
		}
		sample := []rune(paras[index])
		if len(sample) > 160 {
			sample = append(sample[:160], '…')
		}
		evidence = append(evidence, fmt.Sprintf("%s · %s · 第 %d 段\n%s", source, r.Chapter, index+1, string(sample)))
	}
	r.Evidence = strings.Join(evidence, "\n\n")
	r.Status = "completed"
}

func (r AnalysisRun) valid(db *sql.DB) bool {
	var ok int
	return db.QueryRow("SELECT 1 FROM grants g WHERE source_id=? AND revision=? AND "+localRights, r.source, r.revision, libraryToday()).Scan(&ok) == nil
}
func (a *App) GetAnalysisRun(book, id string) (AnalysisRun, error) {
	j := &a.library
	j.Lock()
	r := j.run
	j.Unlock()
	if r.ID == "" || r.ID != id || r.book != book || a.activeProject() != book {
		return AnalysisRun{}, errGrant
	}
	db, err := a.project(book)
	if err != nil {
		return AnalysisRun{}, err
	}
	if r.source != "" && !r.valid(db) {
		return AnalysisRun{}, errGrant
	}
	return r, nil
}

func (a *App) CancelAnalysis(book, id string) error {
	j := &a.library
	j.Lock()
	defer j.Unlock()
	if id == "" || j.run.ID != id || j.run.book != book {
		return errGrant
	}
	j.cancel()
	j.run = AnalysisRun{ID: id, book: book, ChapterAnalysis: ChapterAnalysis{Status: "cancelled"}}
	return nil
}

func (a *App) SaveNote(book, id, title string) (string, error) {
	return a.SaveChapterNote(book, id, -1, title)
}

func (a *App) SaveChapterNote(book, id string, chapter int, title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 512 {
		return "", errors.New("请核对素材卡标题")
	}
	r, err := a.GetAnalysisRun(book, id)
	if err != nil || r.Status != "completed" {
		return "", errGrant
	}
	if len(r.Results) > 0 {
		if chapter < 0 || chapter >= len(r.Results) || r.Results[chapter].Status != "completed" {
			return "", errors.New("请选择已完成分析的章节")
		}
		r.ChapterAnalysis = r.Results[chapter]
	} else if chapter != -1 {
		return "", errors.New("本次分析为单章")
	}
	db, err := a.project(book)
	if err != nil {
		return "", err
	}
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	note := newID()
	if _, err = tx.Exec("INSERT INTO notes VALUES(?,?,?,?)", note, title, r.Body, r.Evidence); err != nil {
		return "", err
	}
	if err = libraryChanged(tx.Exec("INSERT INTO note_sources SELECT ?,source_id FROM grants g WHERE source_id=? AND revision=? AND "+localRights, note, r.source, r.revision, libraryToday())); err != nil {
		return "", err
	}
	return note, tx.Commit()
}

func (a *App) SearchNotes(book, q string) ([]LibraryNote, error) {
	db, err := a.libraryDB(book)
	if err != nil {
		return nil, err
	}
	if len(q) > 512 {
		return nil, errors.New("检索词过长")
	}
	return queryNotes(db, "", "", q)
}

func queryNotes(db *sql.DB, id, dest, q string) ([]LibraryNote, error) {
	rows, err := db.Query(`SELECT n.id,n.title,n.body,n.evidence,group_concat(g.revision,',' ORDER BY s.source_id) FROM notes n JOIN note_sources s ON n.id=s.note_id LEFT JOIN grants g ON s.source_id=g.source_id
 WHERE (?='' OR n.id=?) AND instr(lower(n.title||n.body||n.evidence),lower(?))>0
 GROUP BY n.id HAVING count(*)=sum(CASE WHEN `+localRights+` AND (?='' OR json_extract(g.rights,'$.destination')=?) THEN 1 ELSE 0 END)
 ORDER BY n.rowid DESC`, id, id, q, libraryToday(), dest, dest)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	notes := []LibraryNote{}
	for rows.Next() {
		var n LibraryNote
		if err = rows.Scan(&n.ID, &n.Title, &n.Body, &n.Evidence, &n.Revision); err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

func libraryContext(db *sql.DB, ids []string, dest string) (string, error) {
	if len(ids) == 0 {
		return "", nil
	}
	if strings.TrimSpace(dest) == "" || len(ids) > 20 {
		return "", errGrant
	}
	var notes []LibraryNote
	for _, id := range ids {
		if id == "" {
			return "", errGrant
		}
		found, err := queryNotes(db, id, dest, "")
		if err != nil || len(found) != 1 {
			return "", errGrant
		}
		notes = append(notes, found[0])
	}
	data, err := json.Marshal(notes)
	return string(data), err
}
