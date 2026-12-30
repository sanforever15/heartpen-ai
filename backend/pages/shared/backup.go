package shared

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"heartpen-ai/internal/store"
	"heartpen-ai/pages/ai"
	"heartpen-ai/pages/creation"
	"heartpen-ai/pages/library"
	"heartpen-ai/pages/models"
)

func VerifyRestore(raw []byte) (creation.Project, error) {
	dir, e := os.MkdirTemp("", "心笔备份校验-")
	if e != nil {
		return creation.Project{}, e
	}
	defer os.RemoveAll(dir)
	tmp, e := store.Open(dir)
	if e != nil {
		return creation.Project{}, e
	}
	defer tmp.Close()
	return Restore(&Shared{Store: tmp, Creation: &creation.Creation{Store: tmp}}, raw)
}

func (a *Shared) VerifyBackup() (creation.Project, error) {
	path, e := runtime.OpenFileDialog(a.Store.Ctx, runtime.OpenDialogOptions{Title: "仅校验备份", Filters: []runtime.FileFilter{{DisplayName: "心笔备份", Pattern: "*.heartpen"}}})
	if e != nil || path == "" {
		return creation.Project{}, e
	}
	raw, e := store.ReadLimited(path, maxArchiveFile)
	if e != nil {
		return creation.Project{}, e
	}
	return VerifyRestore(raw)
}

type Archive struct {
	Format int
	Book   creation.Project
	Rows   map[string][][]any
}

type extendedHeader struct {
	creation.Project
	Format int
}

// 固定清单排除密钥、素材、索引与模型会话。恢复时仅重建应用定义的表。
var archiveTables = []string{"sections", "drafts", "revisions", "story_entries", "story_merges", "story_finals", "summaries", "story_jobs"}

const maxArchive = 128 << 20

const maxArchiveFile = 513 << 20

func backupTables(tx *sql.Tx) ([]string, int, error) {
	ok, err := creation.HasPlans(tx)
	if !ok || err != nil {
		return archiveTables, 2, err
	}
	return slices.Concat(archiveTables, []string{"writing_plans"}), 3, nil
}

func BuildArchive(a *Shared, id string) ([]byte, error) {
	p, e := creation.Metadata(a.Creation, id)
	if e != nil {
		return nil, e
	}
	db, e := a.Store.Project(id)
	if e != nil {
		return nil, e
	}
	tx, e := db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = creation.CheckChapters(tx); e != nil {
		return nil, e
	}
	tables, version, e := backupTables(tx)
	if e != nil {
		return nil, e
	}
	data := Archive{version, p, map[string][][]any{}}
	for _, name := range tables {
		e = walkArchiveRows(tx, "SELECT * FROM "+name, func(values []any) error {
			data.Rows[name] = append(data.Rows[name], values)
			return nil
		})
		if e != nil {
			return nil, e
		}
	}
	raw, e := json.Marshal(data)
	if e != nil {
		return nil, e
	}
	if len(raw)+65 > maxArchive {
		return nil, errors.New("作品归档超过 128 MiB，请使用扩展备份")
	}
	backup := append([]byte(fmt.Sprintf("%x\n", sha256.Sum256(raw))), raw...)
	if _, e = VerifyRestore(backup); e != nil {
		return nil, e
	}
	return backup, nil
}

func verifyChecksum(data []byte) error {
	if len(data) <= 65 || len(data) > maxArchiveFile {
		return errors.New("备份大小异常")
	}
	sum := sha256.Sum256(data[65:])
	if string(data[:64]) != hex.EncodeToString(sum[:]) || data[64] != '\n' {
		return errors.New("备份校验失败")
	}
	return nil
}

func verify(data []byte) (ar Archive, e error) {
	if len(data) > maxArchive {
		return ar, errors.New("普通备份过大")
	}
	if e = verifyChecksum(data); e != nil {
		return ar, e
	}
	if e = json.Unmarshal(data[65:], &ar); e != nil || ar.Format < 1 || ar.Format > 3 || !creation.ValidProject(ar.Book) {
		return ar, errors.New("备份格式不兼容")
	}
	return ar, nil
}

func Restore(a *Shared, data []byte) (creation.Project, error) {
	var ar Archive
	var scan *bufio.Scanner
	var limit *io.LimitedReader
	if len(data) > 67 && data[65] == 0x1f && data[66] == 0x8b {
		if e := verifyChecksum(data); e != nil {
			return creation.Project{}, e
		}
		z, e := gzip.NewReader(bytes.NewReader(data[65:]))
		if e != nil {
			return creation.Project{}, e
		}
		defer z.Close()
		limit = &io.LimitedReader{R: z, N: expandedLimit + 1}
		scan = bufio.NewScanner(limit)
		scan.Buffer(nil, recordLimit)
		var header extendedHeader
		if !scan.Scan() || json.Unmarshal(scan.Bytes(), &header) != nil || !creation.ValidProject(header.Project) || (header.Format != 0 && header.Format != 2 && header.Format != 3) {
			return creation.Project{}, errors.New("扩展备份格式无效")
		}
		ar.Book, ar.Format = header.Project, header.Format
	} else {
		var e error
		ar, e = verify(data)
		if e != nil {
			return creation.Project{}, e
		}
	}
	if len(ar.Book.Title+"（恢复）") <= 512 {
		ar.Book.Title += "（恢复）"
	}
	return creation.Create(a.Creation, ar.Book, func(tx *sql.Tx) error {
		tables := archiveTables
		if ar.Format == 3 {
			if _, e := tx.Exec(creation.PlanSchema); e != nil {
				return e
			}
			tables = slices.Concat(tables, []string{"writing_plans"})
		}
		for _, name := range tables {
			for _, row := range ar.Rows[name] {
				if e := insertArchiveRow(tx, name, row); e != nil {
					return e
				}
			}
		}
		if scan != nil {
			if e := restoreExtended(tx, scan, tables); e != nil {
				return e
			}
			if limit.N == 0 {
				return errors.New("备份展开过大")
			}
		}
		if ar.Format == 3 {
			var invalid bool
			if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM writing_plans WHERE scope LIKE '场景/%' AND scope NOT IN (SELECT '场景/'||id FROM sections))").Scan(&invalid); e != nil {
				return e
			}
			if invalid {
				return errors.New("场景规划引用了不存在的章节")
			}
		}
		if ar.Format < 2 {
			if _, e := tx.Exec(store.InvalidateOldSummaries); e != nil {
				return e
			}
		}
		if e := creation.CheckChapters(tx); e != nil {
			return e
		}
		if e := creation.CheckBodies(tx, false); e != nil {
			return e
		}
		if e := creation.CheckBodies(tx, true); e != nil {
			return e
		}
		if e := checkArchiveRecords(tx); e != nil {
			return e
		}
		_, e := creation.ChapterRow(tx, ar.Book.LastID)
		return e
	})
}

func walkArchiveRows(tx *sql.Tx, query string, visit func([]any) error) error {
	rows, e := tx.Query(query)
	if e != nil {
		return e
	}
	cols, e := rows.Columns()
	if e != nil {
		rows.Close()
		return e
	}
	for rows.Next() {
		values := make([]any, len(cols))
		args := make([]any, len(cols))
		for i := range args {
			args[i] = &values[i]
		}
		if e = rows.Scan(args...); e != nil {
			rows.Close()
			return e
		}
		if e = visit(values); e != nil {
			rows.Close()
			return e
		}
	}
	return rows.Err()
}

func insertArchiveRow(tx *sql.Tx, name string, row []any) error {
	if len(row) == 0 || len(row) > 32 {
		return errors.New("备份字段错误")
	}
	if _, e := tx.Exec("INSERT INTO "+name+" VALUES(?"+strings.Repeat(",?", len(row)-1)+")", row...); e != nil {
		return e
	}
	return nil
}

const expandedLimit = 512 << 20

const recordLimit = 96 << 20

// 压缩备份逐行读写，不把全部章节及其修订同时留在内存中。
type backupRow struct {
	Table  string
	Fields []any
	// 保留原有会话字段顺序，旧程序可忽略附加的收藏信息。
	FavoriteAt int64 `json:",omitempty"`
	PlanCount  int64 `json:",omitempty"`
}

var extendedTables = []string{"catalog_entries", "sources", "grants", "notes", "note_sources", "ai_runs"}

func ExtendedArchive(a *Shared, id string) ([]byte, string, error) {
	db, e := a.Store.Project(id)
	if e != nil {
		return nil, "", e
	}
	tx, e := db.Begin()
	if e != nil {
		return nil, "", e
	}
	defer tx.Rollback()
	if e = creation.CheckChapters(tx); e != nil {
		return nil, "", e
	}
	var p creation.Project
	if e = tx.QueryRow("SELECT * FROM project_meta WHERE id=?", id).Scan(&p.ID, &p.Title, &p.Mode, &p.Genre, &p.Summary, &p.Target, &p.Status, &p.LastID, &p.Edited); e != nil {
		return nil, "", e
	}
	// 临时白名单仅在此快照中使用，事务结束后回滚。
	if _, e = tx.Exec(`
 CREATE TEMP TABLE transferable AS SELECT source_id FROM grants g WHERE `+library.LocalRights+` AND json_extract(g.rights,'$.export')=1;
 CREATE TEMP TABLE transferable_notes AS SELECT note_id FROM note_sources GROUP BY note_id HAVING count(*)=sum(source_id IN (SELECT source_id FROM transferable))`, library.LibraryToday()); e != nil {
		return nil, "", e
	}
	queries := map[string]string{
		"sources":      "SELECT * FROM sources WHERE id IN transferable",
		"grants":       `SELECT source_id,json_object('holder',json_extract(rights,'$.holder'),'basis',json_extract(rights,'$.basis'),'expires',json_extract(rights,'$.expires')) FROM grants WHERE source_id IN transferable`,
		"notes":        "SELECT * FROM notes WHERE id IN transferable_notes",
		"note_sources": "SELECT * FROM note_sources WHERE note_id IN transferable_notes",
		"ai_runs": `SELECT thread,chapter,json_extract(data,'$.request.task'),json_extract(data,'$.request.text'),json_extract(data,'$.request.observer'),stamp,text,coalesce(json_extract(data,'$.rejected'),'[]'),
		CASE WHEN data->>'$.status' IN ('completed','archived') THEN coalesce(data->>'$.favoriteAt',0) ELSE 0 END,
		coalesce(data->>'$.request.planCount',0) FROM
		(SELECT rowid,thread,chapter,data,json_extract(data,'$.stamp') stamp,json_extract(data,'$.text') text FROM ai_runs)
		WHERE json_extract(data,'$.status') IN ('completed','archived','rejected') AND coalesce(json_array_length(data,'$.request.refs'),0)=0 ORDER BY rowid`,
	}
	var buf bytes.Buffer
	buf.Write(make([]byte, 65))
	z := gzip.NewWriter(&buf)
	size := 0
	put := func(item any) error {
		line, err := json.Marshal(item)
		if err != nil {
			return err
		}
		size += len(line) + 1
		if size > expandedLimit || len(line) >= recordLimit {
			return errors.New("压缩备份展开超过 512 MiB 或单条记录超过 96 MiB")
		}
		_, err = z.Write(append(line, '\n'))
		return err
	}
	tables, version, e := backupTables(tx)
	if e != nil {
		return nil, "", e
	}
	if e = put(extendedHeader{p, version}); e != nil {
		return nil, "", e
	}
	var excluded []string
	saved := 0
	for _, name := range slices.Concat(tables, extendedTables) {
		query := queries[name]
		if query == "" {
			query = "SELECT * FROM " + name
		}
		included := 0
		e = walkArchiveRows(tx, query, func(fields []any) error {
			included++
			row := backupRow{Table: name, Fields: fields}
			if name == "ai_runs" {
				row.Fields = fields[:8]
				at, ok := fields[8].(int64)
				if !ok || at < 0 {
					return errors.New("指令收藏时间无效")
				}
				if at > 0 {
					row.FavoriteAt = at
					if fields[2] == "大纲规划" {
						if row.PlanCount, ok = fields[9].(int64); !ok {
							return errors.New("收藏指令规划章数无效")
						}
					}
					saved++
				}
			}
			return put(row)
		})
		if e != nil {
			return nil, "", e
		}
		if label := map[string]string{"sources": "来源", "notes": "素材卡", "ai_runs": "对话轮次"}[name]; label != "" {
			var count int
			if e = tx.QueryRow("SELECT count(*) FROM " + name).Scan(&count); e != nil {
				return nil, "", e
			}
			excluded = append(excluded, fmt.Sprintf("%s %d", label, count-included))
		}
	}
	if e = z.Close(); e != nil {
		return nil, "", e
	}
	if buf.Len() > maxArchiveFile {
		return nil, "", errors.New("压缩备份文件过大")
	}
	data := buf.Bytes()
	copy(data, fmt.Sprintf("%x\n", sha256.Sum256(data[65:])))
	report := "已排除 " + strings.Join(excluded, "、")
	var total int
	if e = tx.QueryRow("SELECT count(*) FROM ai_runs WHERE data->>'$.favoriteAt'>0").Scan(&total); e != nil {
		return nil, "", e
	}
	if total > 0 {
		report += fmt.Sprintf("。常用指令保留 %d 条，排除 %d 条", saved, total-saved)
	}
	return data, report, nil
}

func restoreExtended(tx *sql.Tx, scan *bufio.Scanner, tables []string) error {
	var book string
	if e := tx.QueryRow("SELECT id FROM project_meta").Scan(&book); e != nil {
		return e
	}
	threads := map[string]string{}
	for scan.Scan() {
		var r backupRow
		if json.Unmarshal(scan.Bytes(), &r) != nil || (!slices.Contains(tables, r.Table) && !slices.Contains(extendedTables, r.Table)) {
			return errors.New("压缩备份记录无效")
		}
		if r.Table != "ai_runs" && (r.FavoriteAt != 0 || r.PlanCount != 0) {
			return errors.New("收藏信息须属于对话记录")
		}
		switch r.Table {
		case "grants":
			if len(r.Fields) != 2 {
				return errors.New("资料授权字段错误")
			}
			raw, _ := r.Fields[1].(string)
			var g library.SourceGrant
			if json.Unmarshal([]byte(raw), &g) != nil || strings.TrimSpace(g.Holder) == "" || strings.TrimSpace(g.Basis) == "" {
				return errors.New("资料声明错误")
			}
			// 旧包不能替新作品授予本地、训练、导出或外发权限。
			rights, _ := json.Marshal(library.SourceGrant{Holder: g.Holder, Basis: g.Basis, Expires: g.Expires})
			r.Fields = []any{r.Fields[0], store.NewID(), string(rights), ""}
		case "ai_runs":
			if len(r.Fields) != 7 && len(r.Fields) != 8 {
				return errors.New("会话字段错误")
			}
			var f [8]string
			for i, v := range r.Fields {
				s, ok := v.(string)
				if !ok {
					return errors.New("会话内容无效")
				}
				f[i] = s
			}
			if f[0] == "" || models.AITasks[f[2]] == "" || f[4] == "" {
				return errors.New("会话缺少编号、任务或观察者")
			}
			if threads[f[0]] == "" {
				threads[f[0]] = store.NewID()
			}
			request := models.AIRequest{ProjectID: book, Thread: threads[f[0]], ChapterID: f[1], Task: f[2], Text: f[3], Observer: f[4]}
			run := ai.AIRun{ID: store.NewID(), Request: request, Stamp: f[5], Text: f[6], Status: "archived"}
			if r.FavoriteAt < 0 || r.PlanCount < 0 || r.PlanCount > 30 ||
				r.PlanCount != 0 && (request.Task != "大纲规划" || r.FavoriteAt == 0) {
				return errors.New("收藏时间或规划章数无效")
			}
			if r.FavoriteAt > 0 {
				if !models.HasVisibleText(request.Text) || len(request.Text) > 64000 ||
					request.Observer != "作者" && request.Task != "构思" && request.Task != "剧情推演" {
					return errors.New("收藏指令内容或视角无效")
				}
				run.FavoriteAt = r.FavoriteAt
				run.ImportedFavorite = true
				run.Request.PlanCount = int(r.PlanCount)
			}
			if len(r.Fields) == 8 {
				if json.Unmarshal([]byte(f[7]), &run.Rejected) != nil {
					return errors.New("会话拒绝记录无效")
				}
				count := strings.Count(strings.TrimSpace(run.Text), "\n") + 1
				for i, n := range run.Rejected {
					if n < 0 || n >= count || i > 0 && n <= run.Rejected[i-1] {
						return errors.New("会话拒绝段落无效")
					}
				}
			}
			data, _ := json.Marshal(run)
			r.Fields = []any{run.ID, request.Thread, request.ChapterID, string(data), nil, nil, nil}
		}
		if e := insertArchiveRow(tx, r.Table, r.Fields); e != nil {
			return e
		}
	}
	return scan.Err()
}

func (a *Shared) CreateExtendedBackup(id string) (string, error) {
	path, e := runtime.SaveFileDialog(a.Store.Ctx, runtime.SaveDialogOptions{Title: "另存为新文件", DefaultFilename: "心笔扩展备份.heartpen", Filters: []runtime.FileFilter{{DisplayName: "心笔备份", Pattern: "*.heartpen"}}})
	if e != nil || path == "" {
		return "", e
	}
	return WriteExtendedBackup(a, id, path, library.LibraryToday())
}

func WriteExtendedBackup(a *Shared, id, path, day string) (string, error) {
	a.Models.Jobs.Lock()
	defer a.Models.Jobs.Unlock()
	if e := models.InitModels(a.Models); e != nil {
		return "", e
	}
	if len(a.Models.Jobs.Active) != 0 {
		return "", errors.New("请先完成或取消模型请求，再创建扩展备份")
	}
	data, report, e := ExtendedArchive(a, id)
	if e != nil {
		return "", e
	}
	if _, e = VerifyRestore(data); e != nil {
		return "", e
	}
	if day != library.LibraryToday() {
		return "", errors.New("日期已变化，请重新备份以复核素材授权期限")
	}
	if _, e = store.WriteNewFile(path, ".heartpen", data); e != nil {
		return "", e
	}
	return report, nil
}

func (a *Shared) CreateBackup(id string) (bool, error) {
	data, e := BuildArchive(a, id)
	if e != nil {
		return false, e
	}
	return a.Store.WriteFile("心笔作品备份", ".heartpen", data)
}

func (a *Shared) RestoreBackup() (creation.Project, error) {
	path, e := runtime.OpenFileDialog(a.Store.Ctx, runtime.OpenDialogOptions{Title: "恢复到新作品", Filters: []runtime.FileFilter{{DisplayName: "心笔备份", Pattern: "*.heartpen"}}})
	if e != nil || path == "" {
		return creation.Project{}, e
	}
	data, e := store.ReadLimited(path, maxArchiveFile)
	if e != nil {
		return creation.Project{}, e
	}
	return Restore(a, data)
}
