package library

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"heartpen-ai/internal/store"
)

// ponytail: 每种分析只留最近一份手动进度，多版本历史再按轮次区分。
const reviewSchema = `CREATE TABLE IF NOT EXISTS library_reviews(
 source TEXT NOT NULL REFERENCES sources(id),kind TEXT NOT NULL,revision TEXT NOT NULL,
 token TEXT NOT NULL UNIQUE,data TEXT NOT NULL,PRIMARY KEY(source,kind));
 CREATE TRIGGER IF NOT EXISTS clear_library_review AFTER UPDATE ON grants BEGIN
 DELETE FROM library_reviews WHERE source=OLD.source_id; END;`

// 旧表按来源唯一。在本次保存事务内迁移，保存冲突或旧数据异常时一并回滚。
const migrateReviews = `DROP TRIGGER IF EXISTS clear_library_review;
 ALTER TABLE library_reviews RENAME TO library_reviews_old;` + reviewSchema + `
 INSERT INTO library_reviews SELECT source,json_extract(data,'$.kind'),revision,token,data FROM library_reviews_old;
 DROP TABLE library_reviews_old;`

type ReviewProgress struct {
	Chapter  int            `json:"chapter"`
	Filter   string         `json:"filter"`
	Titles   map[int]string `json:"titles"`
	Reviewed []int          `json:"reviewed"`
	Kind     string         `json:"kind"`
	Python   bool           `json:"python"`
	Saved    []int          `json:"saved"`
	Changed  int            `json:"changed"`
}

type reviewDraft struct {
	ReviewProgress
	Series   string
	Revision string
	Checks   map[int]string
	Updated  string
	Failed   []int
}

type ReviewSummary struct {
	Token    string `json:"token"`
	Chapter  int    `json:"chapter"`
	Updated  string `json:"updated"`
	Reviewed int    `json:"reviewed"`
	Saved    int    `json:"saved"`
	Failed   *int   `json:"failed"`
}

func (r AnalysisRun) noteSeries() string {
	if r.series != "" {
		return r.series
	}
	return r.ID
}

func (d reviewDraft) valid(n int) bool {
	if d.Chapter < 0 || d.Chapter >= n || len(d.Reviewed) > n || len(d.Titles) > n || len(d.Series) != 32 || !validWorkerID.MatchString(d.Series) {
		return false
	}
	switch d.Filter {
	case "", "已核实", "待核对", "已保存", "失败":
	default:
		return false
	}
	for i, title := range d.Titles {
		if i < 0 || i >= n || len(title) > 512 || strings.ContainsRune(title, 0) {
			return false
		}
	}
	for _, i := range d.Reviewed {
		if i < 0 || i >= n {
			return false
		}
	}
	return true
}

func reviewCheck(part ChapterAnalysis) string {
	data, _ := json.Marshal(part)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (a *Library) SaveReview(book, id, expected string, progress ReviewProgress) (string, error) {
	r, err := a.GetAnalysisRun(book, id)
	if err != nil {
		return "", err
	}
	progress.Kind, progress.Python, progress.Saved, progress.Changed = r.kind, r.python, nil, 0
	d := reviewDraft{ReviewProgress: progress, Series: r.noteSeries(), Revision: r.Revision, Checks: map[int]string{}}
	if r.Status != "completed" || !d.valid(len(r.Results)) {
		return "", errors.New("请选择整书分析中有效的章节和标题")
	}
	d.Updated = store.NowText()
	d.Failed = []int{}
	for i, part := range r.Results {
		if part.Status == "failed" {
			d.Failed = append(d.Failed, i)
		}
	}
	for _, i := range d.Reviewed {
		title, edited := d.Titles[i]
		if r.Results[i].Status != "completed" || d.Checks[i] != "" || (edited && strings.TrimSpace(title) == "") {
			return "", errors.New("请检查已核实章节和标题")
		}
		d.Checks[i] = reviewCheck(r.Results[i])
	}
	data, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	tx, err := a.editLibrary(book)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var legacy bool
	if err = tx.QueryRow("SELECT count(*)=1 FROM pragma_table_info('library_reviews') WHERE pk>0").Scan(&legacy); err != nil {
		return "", err
	}
	schema := reviewSchema
	if legacy {
		schema = migrateReviews
	}
	if _, err = tx.Exec(schema); err != nil {
		return "", err
	}
	token := store.NewID()
	res, err := tx.Exec(`INSERT INTO library_reviews
 SELECT source_id,?,revision,?,? FROM grants g WHERE source_id=? AND revision=? AND `+LocalRights+`
 AND coalesce((SELECT token FROM library_reviews WHERE source=g.source_id AND kind=?),'')=?
 ON CONFLICT(source,kind) DO UPDATE SET revision=excluded.revision,token=excluded.token,data=excluded.data`,
		r.kind, token, string(data), r.source, r.Revision, LibraryToday(), r.kind, expected)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return "", errors.New("进度或授权已变更，请重新打开资料核对")
	}
	return token, tx.Commit()
}

func (a *Library) DeleteReview(book, source, token string) error {
	tx, err := a.editLibrary(book)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = libraryChanged(tx.Exec("DELETE FROM library_reviews WHERE source=? AND token=?", source, token)); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *Library) ResumeReview(book, source, token string) (string, error) {
	db, err := LibraryDB(a, book)
	if err != nil {
		return "", err
	}
	var data []byte
	err = db.QueryRow(`SELECT d.data FROM library_reviews d JOIN grants g ON g.source_id=d.source AND g.revision=d.revision
 WHERE d.source=? AND d.token=? AND `+LocalRights, source, token, LibraryToday()).Scan(&data)
	if err != nil {
		return "", errors.New("进度或授权已失效，请重新打开资料确认")
	}
	var d reviewDraft
	if json.Unmarshal(data, &d) != nil || !d.valid(10000) {
		return "", errors.New("核对进度损坏，请重新分析")
	}
	if d.Titles == nil {
		d.Titles = map[int]string{}
	}
	// 保存进度之后仍可入库，实际卡片优先于当时的标题和标记。
	rows, err := db.Query(`SELECT id,title FROM notes JOIN note_sources ON note_id=id WHERE source_id=? AND id GLOB ?`, source, d.Series+"-*")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	d.Saved = nil
	for rows.Next() {
		var id, title string
		if err = rows.Scan(&id, &title); err != nil {
			return "", err
		}
		i, e := strconv.Atoi(strings.TrimPrefix(id, d.Series+"-"))
		if e != nil || i < 0 || i >= 10000 {
			return "", errors.New("素材卡章节无效")
		}
		d.Saved = append(d.Saved, i)
		d.Titles[i] = title
		delete(d.Checks, i)
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	return a.startAnalysis(book, source, -1, d.Kind, d.Python, &d)
}

func (d *reviewDraft) restore(parts []ChapterAnalysis) *ReviewProgress {
	d.Reviewed = nil
	for i, part := range parts {
		if check := d.Checks[i]; check != "" && part.Status == "completed" && check == reviewCheck(part) {
			d.Reviewed = append(d.Reviewed, i)
		}
	}
	d.Changed = len(d.Checks) - len(d.Reviewed)
	state := "待核对"
	switch {
	case parts[d.Chapter].Status == "failed":
		state = "失败"
	case slices.Contains(d.Saved, d.Chapter):
		state = "已保存"
	case slices.Contains(d.Reviewed, d.Chapter):
		state = "已核实"
	}
	if d.Filter != state {
		d.Filter = ""
	}
	return &d.ReviewProgress
}
