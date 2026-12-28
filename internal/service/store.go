package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"autoanime/internal/feed"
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

// Legacy feeds remain generic RSS. Pending items and tasks snapshot their
// episode and destination so future edits cannot retarget a download.
const seriesSchema = `
ALTER TABLE subscriptions ADD COLUMN rule TEXT NOT NULL DEFAULT '{}';
ALTER TABLE entries ADD COLUMN season INTEGER NOT NULL DEFAULT 0;
ALTER TABLE entries ADD COLUMN episode INTEGER NOT NULL DEFAULT 0;
ALTER TABLE entries ADD COLUMN series TEXT NOT NULL DEFAULT '';
CREATE INDEX seen_episode ON entries(subscription_id, season, episode);
ALTER TABLE tasks ADD COLUMN season INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN episode INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN series TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN library_path TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN library_error TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX single_episode ON tasks(subscription_id,season,episode) WHERE episode>0;
CREATE INDEX awaiting_library ON tasks(hash) WHERE series<>'' AND library_path='' AND library_error='' AND add_error='';
PRAGMA user_version = 2;`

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
		fallthrough
	case 1:
		if _, err = tx.ExecContext(ctx, seriesSchema); err != nil {
			return err
		}
		fallthrough
	case 2:
		// Older servers must not silently ignore strict subtitle filters.
		if _, err = tx.ExecContext(ctx, `CREATE TABLE settings (id INTEGER PRIMARY KEY CHECK(id=1), value TEXT NOT NULL);
INSERT INTO settings VALUES (1,'{}'); PRAGMA user_version = 3;`); err != nil {
			return err
		}
	case 3:
	default:
		return fmt.Errorf("不支持的数据库版本 %d", version)
	}
	return tx.Commit()
}

var errSelection = errors.New("所选发布已变化、已在队列中或同集多选，请重新预览")

// A nil save denotes a scheduled sync. Explicit saves establish a baseline
// for everything except a requested backfill or selected release keys.
func (s *Service) stage(ctx context.Context, sub *model.Subscription, items []model.Item, save *model.SaveRequest) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rule, err := json.Marshal(sub.Rule)
	if err != nil {
		return err
	}
	if sub.ID == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO subscriptions(name,url,include,exclude,last_check,rule) VALUES(?,?,?,?,?,?)`, sub.Name, sub.URL, sub.Include, sub.Exclude, sub.LastCheck, string(rule))
		if err != nil {
			return err
		}
		sub.ID, err = res.LastInsertId()
		if err != nil {
			return err
		}
	} else if save != nil {
		if err := prunePending(ctx, tx, *sub); err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `UPDATE subscriptions SET name=?,url=?,include=?,exclude=?,last_check=?,last_error='',rule=? WHERE id=? RETURNING enabled`, sub.Name, sub.URL, sub.Include, sub.Exclude, sub.LastCheck, string(rule), sub.ID).Scan(&sub.Enabled)
		if err != nil {
			return err
		}
	}
	selected := map[string]bool{}
	if save != nil {
		for _, key := range save.Selected {
			selected[key] = true
		}
	}
	if err = markTaken(ctx, tx, *sub, items, save == nil); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO entries(subscription_id,guid,title,url,season,episode,series)
 VALUES(?,?,?,?,?,?,?) ON CONFLICT(subscription_id,guid) DO UPDATE SET title=excluded.title, url=excluded.url,
 season=excluded.season,episode=excluded.episode,series=excluded.series WHERE entries.url=''`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	claimed := map[int]bool{}
	// Stage requested releases first so the RSS order cannot override a
	// user's choice. Otherwise the first matching release wins per episode.
	if len(selected) > 0 {
		var chosen, rest []model.Item
		for _, item := range items {
			if selected[item.Key] {
				chosen = append(chosen, item)
			} else {
				rest = append(rest, item)
			}
		}
		items = append(chosen, rest...)
	}
	for _, item := range items {
		if item.Taken {
			// Refresh an expiring URL only for the same staged release.
			if _, err = tx.ExecContext(ctx, `UPDATE entries SET url=? WHERE subscription_id=? AND guid=? AND url<>'' AND title=?`, item.URL, sub.ID, item.GUID, item.Title); err != nil {
				return err
			}
			continue
		}
		if claimed[item.Episode] {
			continue
		}
		explicit := save != nil && (save.Backfill || selected[item.Key])
		download := save == nil || explicit
		if !download {
			item.Title, item.URL = "", ""
		}
		result, err := stmt.ExecContext(ctx, sub.ID, item.GUID, item.Title, item.URL, sub.Rule.Season, item.Episode, sub.Rule.Series)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n > 0 && item.Episode > 0 {
			claimed[item.Episode] = true
		}
		delete(selected, item.Key)
	}
	if len(selected) > 0 {
		return errSelection
	}
	return tx.Commit()
}

// A failed metadata fetch is retryable even after it leaves the RSS. An edit
// must not let such an old intent bypass a narrower rule or a different group.
// Keep its baseline; accepted BT tasks are deliberately not touched.
func prunePending(ctx context.Context, tx *sql.Tx, sub model.Subscription) error {
	filter, err := feed.CompileFilter(sub)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT e.guid,e.title,e.season,e.episode,s.url FROM entries e
 JOIN subscriptions s ON s.id=e.subscription_id WHERE e.subscription_id=? AND e.url<>''`, sub.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var remove []string
	for rows.Next() {
		var it model.Item
		var season, episode int
		var source string
		if err = rows.Scan(&it.GUID, &it.Title, &season, &episode, &source); err != nil {
			return err
		}
		if source != sub.URL || !filter(it.Title) || !feed.Select(&it, sub.Rule) || season != sub.Rule.Season || episode != it.Episode {
			remove = append(remove, it.GUID)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, guid := range remove {
		if _, err = tx.ExecContext(ctx, `UPDATE entries SET url='',title='' WHERE subscription_id=? AND guid=?`, sub.ID, guid); err != nil {
			return err
		}
	}
	return nil
}

// Scheduled polls also respect the initial baseline by episode, not only
// GUID. Explicit picks may revisit the baseline but never duplicate work.
func markTaken(ctx context.Context, tx *sql.Tx, sub model.Subscription, items []model.Item, baseline bool) error {
	check, err := tx.PrepareContext(ctx, `SELECT EXISTS(SELECT 1 FROM accepted WHERE guid=?1)
 OR EXISTS(SELECT 1 FROM entries WHERE subscription_id=?2 AND guid=?1 AND (url<>'' OR ?5))
 OR (?4>0 AND (EXISTS(SELECT 1 FROM tasks WHERE subscription_id=?2 AND season=?3 AND episode=?4 AND episode>0)
 OR EXISTS(SELECT 1 FROM entries WHERE subscription_id=?2 AND season=?3 AND episode=?4 AND (url<>'' OR ?5))))`)
	if err != nil {
		return err
	}
	defer check.Close()
	for i := range items {
		it := &items[i]
		if err = check.QueryRowContext(ctx, it.GUID, sub.ID, sub.Rule.Season, it.Episode, baseline).Scan(&it.Taken); err != nil {
			return err
		}
	}
	return nil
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
	res, err := tx.ExecContext(ctx, `INSERT INTO tasks(hash,subscription_id,title,metadata,season,episode,series)
 SELECT ?,subscription_id,title,?,season,episode,series FROM entries WHERE subscription_id=? AND guid=? AND url<>''
 AND EXISTS(SELECT 1 FROM subscriptions WHERE id=? AND enabled) ON CONFLICT(hash) DO NOTHING`, hash, data, id, item.GUID, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	created := n == 1
	res, err = tx.ExecContext(ctx, `DELETE FROM entries WHERE guid=? AND url<>'' AND EXISTS(SELECT 1 FROM subscriptions WHERE id=? AND enabled)`, item.GUID, id)
	if err != nil {
		return false, err
	}
	n, err = res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO accepted(guid,hash) VALUES(?,?)`, item.GUID, hash); err != nil {
		return false, err
	}
	return created, tx.Commit()
}

const selectSubscriptions = `SELECT id,name,url,include,exclude,enabled,last_check,last_error,rule FROM subscriptions`

func scanSub(row interface{ Scan(...any) error }) (model.Subscription, error) {
	var sub model.Subscription
	var rule string
	err := row.Scan(&sub.ID, &sub.Name, &sub.URL, &sub.Include, &sub.Exclude, &sub.Enabled, &sub.LastCheck, &sub.LastError, &rule)
	if err == nil {
		err = json.Unmarshal([]byte(rule), &sub.Rule)
	}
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
	rows, err := s.db.QueryContext(ctx, "SELECT hash,subscription_id,title,add_error,season,episode,series,library_path,library_error FROM tasks ORDER BY rowid DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []model.Task{}
	for rows.Next() {
		var task model.Task
		if err = rows.Scan(&task.Hash, &task.SubscriptionID, &task.Title, &task.Error, &task.Season, &task.Episode, &task.Series, &task.LibraryPath, &task.LibraryError); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}
