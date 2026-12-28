package store

const runSchema = `CREATE TABLE IF NOT EXISTS ai_runs(id TEXT PRIMARY KEY, thread TEXT, chapter TEXT, data TEXT, before_json TEXT, apply_op TEXT, undo_op TEXT);
 CREATE INDEX IF NOT EXISTS ai_thread ON ai_runs(thread);`

const schema = `CREATE TABLE project_meta(id TEXT PRIMARY KEY,title TEXT,mode TEXT,genre TEXT,summary TEXT,target INTEGER,status TEXT,last_id TEXT,edited TEXT);
CREATE TABLE sections(id TEXT PRIMARY KEY,title TEXT NOT NULL,sort_key INTEGER NOT NULL,volume TEXT,outline TEXT);
CREATE INDEX chapter_order ON sections(sort_key);
CREATE TABLE drafts(chapter_id TEXT PRIMARY KEY REFERENCES sections,version INTEGER NOT NULL,blocks_json TEXT NOT NULL,words INTEGER,updated_at TEXT);
CREATE TABLE revisions(id TEXT PRIMARY KEY,chapter_id TEXT REFERENCES sections,version INTEGER,source TEXT,blocks_json TEXT,created_at TEXT);
CREATE INDEX history ON revisions(chapter_id,version);
CREATE TABLE operations(id TEXT PRIMARY KEY,request_hash BLOB,version INTEGER,revision_id TEXT);
CREATE TRIGGER touch AFTER UPDATE OF version ON drafts BEGIN UPDATE project_meta SET edited=NEW.updated_at,last_id=NEW.chapter_id; END;
`

const librarySchema = `CREATE TABLE IF NOT EXISTS catalog_entries(id TEXT PRIMARY KEY,title TEXT,author TEXT,edition TEXT,origin TEXT,star INTEGER);
 CREATE TABLE IF NOT EXISTS sources(id TEXT PRIMARY KEY,entry_id TEXT REFERENCES catalog_entries(id),name TEXT,chapters TEXT,body TEXT);
 CREATE TABLE IF NOT EXISTS grants(source_id TEXT PRIMARY KEY REFERENCES sources(id),revision TEXT,rights TEXT,revoked TEXT DEFAULT '');
 CREATE TABLE IF NOT EXISTS notes(id TEXT PRIMARY KEY,title TEXT,body TEXT,evidence TEXT);
 CREATE TABLE IF NOT EXISTS note_sources(note_id TEXT REFERENCES notes(id),source_id TEXT REFERENCES sources(id),PRIMARY KEY(note_id,source_id));`

const modelSchema = `CREATE TABLE IF NOT EXISTS model_provider(id TEXT PRIMARY KEY, config TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS model_task(task TEXT PRIMARY KEY, provider TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS model_budget(currency TEXT PRIMARY KEY, amount REAL, hard INTEGER);
 CREATE TABLE IF NOT EXISTS model_usage(id TEXT PRIMARY KEY, project TEXT, stamp TEXT, provider TEXT, task TEXT, currency TEXT, status TEXT, cost REAL, input INTEGER, output INTEGER);
 CREATE TABLE IF NOT EXISTS model_payments(id TEXT PRIMARY KEY REFERENCES model_usage(id),paid REAL NOT NULL CHECK(paid BETWEEN 0 AND 1e9),checked TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS model_ops(op TEXT PRIMARY KEY,preview TEXT,run TEXT);`
