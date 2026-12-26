package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"autoanime/internal/model"
	_ "modernc.org/sqlite"
)

// Entries are subscription-local: a baseline must not prevent an explicit
// backfill on another subscription. Only accepted GUIDs are global, and they
// survive subscription deletion along with the corresponding task.
const schema = `
CREATE TABLE subscriptions (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 name TEXT NOT NULL, url TEXT NOT NULL,
 include TEXT NOT NULL, exclude TEXT NOT NULL,
 enabled INTEGER NOT NULL DEFAULT 1,
 last_check TEXT NOT NULL, last_error TEXT NOT NULL DEFAULT ''
);
CREATE TABLE entries (
 subscription_id INTEGER NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
 guid TEXT NOT NULL, title TEXT NOT NULL, url TEXT NOT NULL,
 PRIMARY KEY(subscription_id, guid)
);
CREATE INDEX pending ON entries(subscription_id) WHERE url <> '';
CREATE TABLE tasks (
 hash TEXT PRIMARY KEY NOT NULL, subscription_id INTEGER NOT NULL,
 title TEXT NOT NULL, metadata BLOB NOT NULL,
 paused INTEGER NOT NULL DEFAULT 0, add_error TEXT NOT NULL DEFAULT ''
);
CREATE TABLE accepted (
 guid TEXT PRIMARY KEY NOT NULL, hash TEXT NOT NULL REFERENCES tasks(hash)
);
PRAGMA user_version = 1;`

func openDB(ctx context.Context, dir string) (*sql.DB, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("请指定数据目录")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, errors.New("数据目录不可用或为符号链接")
	}
	// The database contains subscription tokens. Use a private file, including
	// on the first open, and refuse pre-existing symlinks/devices.
	path := filepath.Join(dir, "autoanime.db")
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		info, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, errors.New("数据库路径必须是常规文件")
		}
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err = file.Chmod(0600); err != nil {
		file.Close()
		return nil, err
	}
	if err = file.Close(); err != nil {
		return nil, err
	}
	// SQLite needs file:///C:/... on Windows; file://C:/... treats the
	// drive letter as the authority instead of part of the local path.
	dbPath := filepath.ToSlash(path)
	if !strings.HasPrefix(dbPath, "/") {
		dbPath = "/" + dbPath
	}
	dsn := url.URL{
		Scheme: "file", Path: dbPath,
		RawQuery: "mode=rw&_foreign_keys=1&_pragma=trusted_schema(OFF)&_pragma=locking_mode(EXCLUSIVE)&_txlock=exclusive",
	}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	// Only short local statements/transactions; never keep a row iterator or
	// transaction open over an RSS request, metadata fetch or engine operation.
	db.SetMaxOpenConns(1)
	if err = migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化数据库失败（请检查版本和是否有其他实例）: %w", err)
	}
	return db, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err = tx.ExecContext(ctx, schema); err != nil {
			return err
		}
	case 1:
	default:
		return fmt.Errorf("不支持的数据库版本 %d", version)
	}
	return tx.Commit()
}

// stage commits the first successful snapshot and the subscription together.
// A nonempty URL is a durable work item. A retry can refresh a signed URL, but
// cannot turn a previously baselined GUID back into a download.
func (s *Service) stage(ctx context.Context, sub *model.Subscription, items []model.Item, download bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if sub.ID == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO subscriptions(name,url,include,exclude,last_check) VALUES(?,?,?,?,?)`, sub.Name, sub.URL, sub.Include, sub.Exclude, sub.LastCheck)
		if err != nil {
			return err
		}
		sub.ID, err = res.LastInsertId()
		if err != nil {
			return err
		}
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO entries(subscription_id,guid,title,url)
 SELECT ?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM accepted WHERE guid=?)
 ON CONFLICT(subscription_id,guid) DO UPDATE SET title=excluded.title, url=excluded.url WHERE entries.url <> ''`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, item := range items {
		if !download {
			item.Title, item.URL = "", ""
		}
		if _, err = stmt.ExecContext(ctx, sub.ID, item.GUID, item.Title, item.URL, item.GUID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) pending(ctx context.Context, id int64) ([]model.Item, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT guid,title,url FROM entries WHERE subscription_id=? AND url<>'' ORDER BY rowid`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []model.Item
	for rows.Next() {
		var item model.Item
		if err = rows.Scan(&item.GUID, &item.Title, &item.URL); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Atomically consume the GUID and store the metadata before touching the
// engine. If two feeds raced, only the first GUID/hash pair can create work.
func (s *Service) accept(ctx context.Context, id int64, item model.Item, hash string, data []byte) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM entries WHERE guid=? AND url<>''
 AND EXISTS(SELECT 1 FROM subscriptions WHERE id=? AND enabled)`, item.GUID, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	res, err = tx.ExecContext(ctx, `INSERT INTO tasks(hash,subscription_id,title,metadata) VALUES(?,?,?,?) ON CONFLICT(hash) DO NOTHING`, hash, id, item.Title, data)
	if err != nil {
		return false, err
	}
	n, err = res.RowsAffected()
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO accepted(guid,hash) VALUES(?,?)`, item.GUID, hash); err != nil {
		return false, err
	}
	return n == 1, tx.Commit()
}

const selectSubscriptions = `SELECT id,name,url,include,exclude,enabled,last_check,last_error FROM subscriptions`

func scanSub(row interface{ Scan(...any) error }) (model.Subscription, error) {
	var sub model.Subscription
	err := row.Scan(&sub.ID, &sub.Name, &sub.URL, &sub.Include, &sub.Exclude, &sub.Enabled, &sub.LastCheck, &sub.LastError)
	return sub, err
}

func (s *Service) subscriptions(ctx context.Context) ([]model.Subscription, error) {
	rows, err := s.db.QueryContext(ctx, selectSubscriptions+" ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	subs := []model.Subscription{}
	for rows.Next() {
		sub, err := scanSub(rows)
		if err != nil {
			return nil, err
		}
		subs = append(subs, sub)
	}
	return subs, rows.Err()
}

func (s *Service) tasks(ctx context.Context) ([]model.Task, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT hash,subscription_id,title,add_error FROM tasks ORDER BY rowid DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []model.Task{}
	for rows.Next() {
		var task model.Task
		if err = rows.Scan(&task.Hash, &task.SubscriptionID, &task.Title, &task.Error); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}
