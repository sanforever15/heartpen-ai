package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// 写锁随进程退出自动释放，后开的窗口只绑定 Reader。
func acquireWriter(root string) (*os.File, error) {
	f, e := os.OpenFile(filepath.Join(root, "写入锁"), os.O_RDWR|os.O_CREATE, 0600)
	if e != nil {
		return nil, e
	}
	e = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if e == nil {
		return f, nil
	}
	f.Close()
	if errors.Is(e, windows.ERROR_LOCK_VIOLATION) {
		return nil, nil
	}
	return nil, e
}

func ReadOnlyDB(path string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(path), RawQuery: "mode=ro&_pragma=query_only(1)"}
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	var v int
	if e = db.QueryRow("PRAGMA user_version").Scan(&v); e == nil && (v < 1 || v > FormatVersion) {
		e = errors.New("作品格式不兼容")
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	return db, nil
}

const FormatVersion = 3

// 下标即目标格式。旧版可能已建好部分表，但仍标为格式 1。
var ApplicationSteps = [FormatVersion + 1]string{
	1: `CREATE TABLE IF NOT EXISTS preferences(id INTEGER PRIMARY KEY,data TEXT NOT NULL);
 INSERT OR IGNORE INTO preferences VALUES(1,'{"fontSize":17,"lineHeight":2,"offline":false}');`,
	2: "CREATE TABLE IF NOT EXISTS editor_positions(project TEXT,chapter TEXT,version INTEGER,start INTEGER,finish INTEGER,PRIMARY KEY(project,chapter));",
	3: modelSchema,
}

var StorySteps = [FormatVersion + 1]string{
	1: schema,
	2: "DROP TRIGGER IF EXISTS story_changed; DROP TRIGGER IF EXISTS story_reordered;" + storySchema +
		"INSERT OR IGNORE INTO story_dependencies SELECT * FROM summary_sources_now;",
	// 旧库无法判断哪些受限视角的摘要已因披露时间变动而过时。
	3: librarySchema + runSchema + InvalidateOldSummaries,
}

const InvalidateOldSummaries = "UPDATE summaries SET stale=1 WHERE observer<>'作者';"

func MigrationSQL(steps [FormatVersion + 1]string, from int) (string, error) {
	var sql strings.Builder
	for i := from + 1; i <= FormatVersion; i++ {
		if strings.TrimSpace(steps[i]) == "" {
			return "", fmt.Errorf("缺少格式 %d 的迁移脚本", i)
		}
		sql.WriteString(steps[i])
		fmt.Fprintf(&sql, "\nPRAGMA user_version=%d;\n", i)
	}
	return sql.String(), nil
}

func UpgradeDatabase(db *sql.DB, backup string, steps [FormatVersion + 1]string) error {
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v < 0 || v > FormatVersion {
		return errors.New("数据库版本不兼容")
	}
	if v == FormatVersion {
		return nil
	}
	script, err := MigrationSQL(steps, v)
	if err != nil {
		return err
	}
	if v > 0 {
		return migrateChecked(db, backup, script)
	}
	var empty bool
	if err := db.QueryRow("SELECT NOT EXISTS(SELECT 1 FROM sqlite_master)").Scan(&empty); err != nil {
		return err
	}
	if !empty {
		return errors.New("数据库缺少格式编号，请先核对备份")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(script); err != nil {
		return err
	}
	return tx.Commit()
}

// 在快照中演练并回滚，原库使用同一段 SQL，在提交前重新核查。
func migrateChecked(db *sql.DB, backup, schema string) error {
	tmp := backup + "." + NewID()
	defer os.Remove(tmp)
	if _, err := db.Exec("VACUUM INTO ?", tmp); err != nil {
		return err
	}
	trial, err := Database(tmp, false)
	if err != nil {
		return err
	}
	apply := func(target *sql.DB, commit bool) error {
		tx, err := target.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.Exec(schema); err != nil {
			return err
		}
		var ok bool
		if err = tx.QueryRow("SELECT (SELECT * FROM pragma_integrity_check)='ok' AND NOT EXISTS(SELECT 1 FROM pragma_foreign_key_check)").Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return errors.New("升级校验失败，已保留原库")
		}
		if !commit {
			return tx.Rollback()
		}
		return tx.Commit()
	}
	err = apply(trial, false)
	closeErr := trial.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if _, err = os.Stat(backup); err == nil {
		backup += "." + NewID()
	} else if !os.IsNotExist(err) {
		return err
	}
	if err = os.Rename(tmp, backup); err != nil {
		return err
	}
	return apply(db, true)
}
