package creation

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"heartpen-ai/internal/store"
)

type Section struct {
	Progress string `json:"progress,omitempty"`
	Before   string `json:"before,omitempty"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Volume   string `json:"volume"`
	Outline  string `json:"outline"`
	Words    int    `json:"words"`
}

type Chapter struct {
	ID         string        `json:"id"`
	Title      string        `json:"title"`
	Volume     string        `json:"volume"`
	Outline    string        `json:"outline"`
	Blocks     []store.Block `json:"blocks"`
	Version    int           `json:"version"`
	RevisionID string        `json:"revisionId"`
	Updated    string        `json:"updated"`
}

type Revision struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Created string `json:"created"`
	Version int    `json:"version"`
}

// 先核对完整目录，避免内连接静默丢掉没有草稿的首章或尾章。
func CheckChapters(db rowReader) error {
	var missing string
	var valid bool
	err := db.QueryRow(`SELECT coalesce((SELECT title FROM sections s LEFT JOIN drafts d ON d.chapter_id=s.id
 WHERE d.chapter_id IS NULL ORDER BY s.sort_key LIMIT 1),''),
 count(*)>0 AND count(*)=count(DISTINCT sort_key) AND min(sort_key)=1 AND max(sort_key)=count(*)
 AND count(*)=(SELECT count(*) FROM drafts) AND EXISTS(SELECT 1 FROM sections WHERE id=(SELECT last_id FROM project_meta))
 FROM sections`).Scan(&missing, &valid)
	if err != nil {
		return err
	}
	if missing != "" {
		return fmt.Errorf("《%s》缺少正文，请保留原库并从备份恢复", missing)
	}
	if !valid {
		return errors.New("作品目录、草稿或上次打开位置不完整，请核对备份")
	}
	return nil
}

// 书架、打开作品和恢复时逐章检查。切章时只校验当前章。
func CheckBodies(db store.StoryReader, history bool) error {
	query := "SELECT title,blocks_json,coalesce(words,-1) FROM sections JOIN drafts ON chapter_id=id"
	if history {
		query = "SELECT s.title || '（历史版本 ' || r.version || '）', r.blocks_json, NULL FROM revisions r LEFT JOIN sections s ON s.id=r.chapter_id"
	}
	rows, err := db.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var title, raw string
		var words *int
		if err = rows.Scan(&title, &raw, &words); err != nil {
			return err
		}
		if _, err = store.DecodeBlocks(raw, words); err != nil {
			return fmt.Errorf("《%s》正文异常，请核对备份：%w", title, err)
		}
	}
	return rows.Err()
}

type rowReader interface{ QueryRow(string, ...any) *sql.Row }

func ChapterRow(db rowReader, cid string) (c Chapter, e error) {
	var raw string
	var words int
	e = db.QueryRow("SELECT id,title,volume,outline,version,blocks_json,updated_at,words FROM sections JOIN drafts ON id=chapter_id WHERE id=?", cid).Scan(&c.ID, &c.Title, &c.Volume, &c.Outline, &c.Version, &raw, &c.Updated, &words)
	if e == nil {
		c.Blocks, e = store.DecodeBlocks(raw, &words)
		if e != nil {
			e = fmt.Errorf("《%s》正文异常，请核对备份：%w", c.Title, e)
		}
	}
	return
}

func LoadChapter(a *Creation, id, cid string) (Chapter, error) {
	db, e := a.Store.Project(id)
	if e != nil {
		return Chapter{}, e
	}
	return ChapterRow(db, cid)
}

func (a *Creation) ReadChapter(id, cid string) (Chapter, error) {
	c, e := LoadChapter(a, id, cid)
	if e != nil {
		return c, e
	}
	db, e := a.Store.Project(id)
	if e == nil {
		_, e = db.Exec("UPDATE project_meta SET last_id=? WHERE last_id<>?", cid, cid)
	}
	return c, e
}

// 保存和 AI 撤销预览都在证据失效前，按最早关联设定的生效章确定摘要范围。
const EvidenceSummaryScope = `chapter IN (
	SELECT id FROM sections WHERE sort_key >= (
		SELECT min(s.sort_key) FROM story_entries e JOIN sections s ON s.id=e.chapter
		JOIN revisions r ON r.id=e.revision WHERE r.chapter_id=? AND e.stale=0))`

// 操作号与请求内容绑定，超时重试时不重复写入或生成历史。
func SaveTx(tx *sql.Tx, cid string, base int, blocks []store.Block, op, source string) (Chapter, error) {
	c, e := ChapterRow(tx, cid)
	if e != nil {
		return c, e
	}
	if op == "" || len(op) > 256 {
		return c, errors.New("保存操作号无效")
	}
	raw, n, e := store.EncodeBlocks(blocks)
	if e != nil {
		return c, e
	}
	input, _ := json.Marshal([]any{cid, base, raw, source})
	hash := sha256.Sum256(input)
	var previous []byte
	var version int
	e = tx.QueryRow("SELECT request_hash,version,revision_id FROM operations WHERE id=?", op).Scan(&previous, &version, &c.RevisionID)
	if e == nil {
		if !bytes.Equal(previous, hash[:]) {
			return c, errors.New("操作号重复使用")
		}
		var result string
		var saved Chapter
		e = tx.QueryRow("SELECT result FROM story_receipts WHERE operation=? AND request='章节保存'", op).Scan(&result)
		if e != nil && e != sql.ErrNoRows {
			return Chapter{}, e
		}
		if e == sql.ErrNoRows || json.Unmarshal([]byte(result), &saved) != nil || saved.ID != cid || saved.Version != version || saved.RevisionID != c.RevisionID || saved.Updated == "" || saved.Title == "" {
			return Chapter{}, errors.New("保存回执缺失或异常，请重新加载并核对现稿")
		}
		saved.Blocks = blocks
		return saved, nil
	}
	if e != sql.ErrNoRows {
		return c, e
	}
	if c.Version != base {
		return c, errors.New("REV_CONFLICT 章节已更新，请先另存本地内容并重新加载")
	}
	if !slices.Equal(c.Blocks, blocks) {
		_, e = tx.Exec("UPDATE summaries SET stale=1 WHERE stale=0 AND "+EvidenceSummaryScope, cid)
		if e != nil {
			return c, e
		}
	}
	c.Version++
	c.Blocks = blocks
	c.Updated = store.NowText()
	if source != "" {
		// 覆盖或恢复前保留尚未进入历史的手写草稿。
		_, e = tx.Exec(`INSERT INTO revisions SELECT ?,chapter_id,version,'变更前草稿',blocks_json,updated_at FROM drafts
 WHERE chapter_id=? AND blocks_json<>? AND NOT EXISTS(SELECT 1 FROM revisions WHERE chapter_id=? AND version=?)`, store.NewID(), cid, raw, cid, base)
		if e != nil {
			return c, e
		}
		c.RevisionID = store.NewID()
		_, e = tx.Exec("INSERT INTO revisions VALUES(?,?,?,?,?,?)", c.RevisionID, cid, c.Version, source, raw, c.Updated)
		if e != nil {
			return c, e
		}
	}
	e = tx.QueryRow("UPDATE drafts SET blocks_json=?,words=?,updated_at=?,version=version+1 WHERE chapter_id=? AND version=? AND (SELECT status FROM project_meta)='在写' RETURNING version", raw, n, c.Updated, cid, base).Scan(&c.Version)
	if e != nil {
		return c, e
	}
	_, e = tx.Exec("INSERT INTO operations VALUES(?,?,?,?)", op, hash[:], c.Version, c.RevisionID)
	if e == nil && (source == "" || source == "手动保存") {
		// 正文已绑定请求哈希，只保存首次响应的章节信息。定稿、恢复和改稿由调用方记录回执。
		saved := c
		saved.Blocks = nil
		result, err := json.Marshal(saved)
		if err != nil {
			return c, err
		}
		_, e = tx.Exec("INSERT INTO story_receipts VALUES(?,'章节保存',?)", op, string(result))
	}
	return c, e
}

func SaveChapter(a *Creation, id, cid string, base int, blocks []store.Block, op, source string) (result Chapter, err error) {
	defer translateSaveError(&err)
	db, e := a.Store.Project(id)
	if e != nil {
		return Chapter{}, e
	}
	tx, e := store.BeginEdit(db)
	if e != nil {
		return Chapter{}, e
	}
	defer tx.Rollback()
	c, e := SaveTx(tx, cid, base, blocks, op, source)
	if e != nil {
		return Chapter{}, e
	}
	return c, tx.Commit()
}

func translateSaveError(err *error) {
	var sqliteErr interface{ Code() int }
	if errors.As(*err, &sqliteErr) {
		switch sqliteErr.Code() & 255 {
		case 5, 6:
			*err = errors.New("DB_BUSY 数据库正忙，请稍后重试或另存副本")
		case 13:
			*err = errors.New("DISK_FULL 可用空间不足，请清理空间后重试或另存到其他磁盘")
		}
	}
}

func (a *Creation) SaveDraft(id, cid string, base int, blocks []store.Block, op string) (Chapter, error) {
	return SaveChapter(a, id, cid, base, blocks, op, "")
}
