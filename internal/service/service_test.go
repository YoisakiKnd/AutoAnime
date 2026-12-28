package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"autoanime/internal/model"
)

// Tests use synthetic identities and exercise the real on-disk SQLite store.
type testFeed struct {
	fetch   func(context.Context, string) ([]model.Item, error)
	torrent func(context.Context, string) ([]byte, error)
}

func (f testFeed) Fetch(ctx context.Context, u string) ([]model.Item, error) { return f.fetch(ctx, u) }
func (f testFeed) Torrent(ctx context.Context, u string) ([]byte, error) {
	if f.torrent != nil {
		return f.torrent(ctx, u)
	}
	return []byte(u), nil
}
func fixed(items ...model.Item) testFeed {
	return testFeed{fetch: func(context.Context, string) ([]model.Item, error) { return items, nil }}
}

type testEngine struct {
	mu     sync.Mutex
	status map[string]string
	fail   bool
	adds   int
	limit  int
}

func (e *testEngine) Limit() int     { return max(1, e.limit) }
func (e *testEngine) SetLimit(n int) { e.limit = n }

func (e *testEngine) Add(data []byte, paused bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.adds++
	if e.fail {
		return errors.New("磁盘忙")
	}
	if e.status == nil {
		e.status = make(map[string]string)
	}
	if paused {
		e.status[string(data)] = "paused"
	} else {
		e.status[string(data)] = "downloading"
	}
	return nil
}
func (e *testEngine) Pause(hash string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.status[hash] = "paused"
	return nil
}
func (e *testEngine) Resume(hash string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.status[hash] = "downloading"
	return nil
}
func (e *testEngine) Progress(hash string) model.Progress {
	e.mu.Lock()
	defer e.mu.Unlock()
	return model.Progress{Status: e.status[hash], Size: 1024, Downloaded: 128, Speed: 16}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func start(t *testing.T, dir string, e *testEngine, f source, interval time.Duration) *Service {
	t.Helper()
	s, err := open(t.Context(), Config{DataDir: dir, Interval: interval}, e, f, func(data []byte) (string, error) {
		if string(data) == "invalid" {
			return "", errors.New("种子错误")
		}
		return string(data), nil
	})
	check(t, err)
	t.Cleanup(func() { check(t, s.Close()) })
	return s
}
func state(t *testing.T, s *Service) model.State {
	t.Helper()
	st, err := s.State(t.Context())
	check(t, err)
	return st
}
func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(time.Millisecond)
	}
}
func waitIdle(t *testing.T, s *Service) {
	t.Helper()
	waitFor(t, func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.active) == 0 })
}
func subscription() model.Subscription {
	return model.Subscription{Name: "动画", URL: "https://fixture.invalid/rss"}
}
func episode(guid, hash string) model.Item {
	return model.Item{GUID: guid, Title: "Show " + guid, URL: hash}
}

func TestPreviewBaselineBackfillDedupAndRestore(t *testing.T) {
	ctx := t.Context()
	name := "数据 ?x=1#%"
	if runtime.GOOS == "windows" {
		name = "数据 x=1#%" // '?' is not a legal filename character on Windows.
	}
	dir := filepath.Join(t.TempDir(), name)
	old := episode("old", "h1")
	latest := episode("new", "h2")
	items := []model.Item{old, episode("trailer", "unused"), {GUID: "skip", Title: "Other", URL: "unused"}}
	f := testFeed{fetch: func(context.Context, string) ([]model.Item, error) { return items, nil }}
	e := &testEngine{}
	s := start(t, dir, e, f, time.Hour)
	input := subscription()
	input.Include = "show"
	input.Exclude = "TRAILER"
	input.ID = 84
	input.LastError = "forged"
	preview, err := s.Preview(ctx, input)
	check(t, err)
	if len(preview) != 1 || preview[0].GUID != old.GUID || preview[0].URL != old.URL || preview[0].Title != old.Title || preview[0].Key == "" || len(state(t, s).Subscriptions) != 0 {
		t.Fatal(preview)
	}
	a, err := s.Create(ctx, input, false)
	check(t, err)
	if a.ID == 84 || !a.Enabled || a.LastError != "" || a.LastCheck == "" {
		t.Fatal(a)
	}
	check(t, s.Subscription(ctx, a.ID, "sync"))
	if st := state(t, s); st.Tasks == nil || len(st.Tasks) != 0 {
		t.Fatal(st)
	}
	check(t, s.Close())
	s = start(t, dir, e, f, time.Hour)
	items = append(items, latest)
	check(t, s.Subscription(ctx, a.ID, "sync"))
	st := state(t, s)
	if len(st.Tasks) != 1 || st.Tasks[0].Hash != "h2" || st.Tasks[0].Speed != 16 || st.Tasks[0].SubscriptionID != a.ID {
		t.Fatal(st)
	}
	// Same GUID with changed URL, distinct GUID for same hash and explicit
	// backfill of another subscription's baseline.
	items = []model.Item{episode("new", "different"), episode("alias", "h2"), old}
	b, err := s.Create(ctx, subscription(), true)
	check(t, err)
	waitIdle(t, s)
	check(t, s.Subscription(ctx, b.ID, "sync"))
	if st = state(t, s); len(st.Tasks) != 2 || e.adds != 2 || st.Tasks[0].Hash != "h1" {
		t.Fatal(st)
	}
	check(t, s.Task(ctx, "h1", "pause"))
	check(t, s.Subscription(ctx, b.ID, "delete"))
	check(t, s.Subscription(ctx, a.ID, "disable"))
	check(t, s.Close())
	e = &testEngine{}
	s = start(t, dir, e, f, time.Hour)
	st = state(t, s)
	if len(st.Tasks) != 2 || st.Tasks[0].Status != "paused" || len(st.Subscriptions) != 1 || st.Subscriptions[0].Enabled {
		t.Fatal(st)
	}
	check(t, s.Task(ctx, "h1", "resume"))
	if state(t, s).Tasks[0].Status != "downloading" {
		t.Fatal("resume")
	}
	check(t, s.Subscription(ctx, a.ID, "enable"))
	items = []model.Item{episode("alias", "changed"), episode("old", "changed")}
	check(t, s.Subscription(ctx, a.ID, "sync"))
	if len(state(t, s).Tasks) != 2 || e.adds != 2 {
		t.Fatal("lost dedup history")
	}
}

func TestFailureDoesNotConsumeItem(t *testing.T) {
	ctx := t.Context()
	var items []model.Item
	var fetchErr error
	fail := true
	f := testFeed{fetch: func(context.Context, string) ([]model.Item, error) { return items, fetchErr }, torrent: func(_ context.Context, u string) ([]byte, error) {
		if fail && u == "offline" {
			return nil, errors.New("无法连接")
		}
		if fail && u == "broken" {
			return []byte("invalid"), nil
		}
		return []byte(u), nil
	}}
	e := &testEngine{fail: true}
	s := start(t, t.TempDir(), e, f, time.Hour)
	bad := subscription()
	bad.Exclude = "["
	if _, err := s.Create(ctx, bad, false); err == nil {
		t.Fatal("invalid regex accepted")
	}
	fetchErr = errors.New("连接失败")
	if _, err := s.Create(ctx, subscription(), false); err == nil || len(state(t, s).Subscriptions) != 0 {
		t.Fatal("bad baseline committed")
	}
	fetchErr = nil
	sub, err := s.Create(ctx, subscription(), false)
	check(t, err)
	items = []model.Item{episode("1", "offline"), episode("2", "broken"), episode("3", "busy")}
	if s.Subscription(ctx, sub.ID, "sync") == nil {
		t.Fatal("missing error")
	}
	st := state(t, s)
	if st.Subscriptions[0].LastError == "" || len(st.Tasks) != 1 || st.Tasks[0].Status != "error" {
		t.Fatal(st)
	}
	e.fail = false
	check(t, s.Task(ctx, "busy", "retry"))
	fail = false
	items = []model.Item{episode("1", "refreshed")}
	check(t, s.Subscription(ctx, sub.ID, "sync"))
	st = state(t, s)
	if st.Subscriptions[0].LastError != "" || len(st.Tasks) != 3 || st.Tasks[0].Hash != "broken" || st.Tasks[1].Hash != "refreshed" || st.Tasks[2].Status != "downloading" {
		t.Fatal(st)
	}
}

func TestSlowFeedCancellationAndDurablePending(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	entered := make(chan struct{})
	f := fixed(episode("a", "hash"))
	f.torrent = func(ctx context.Context, _ string) ([]byte, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	s := start(t, dir, &testEngine{}, f, time.Hour)
	sub, err := s.Create(ctx, subscription(), true)
	check(t, err)
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("backfill not started")
	}
	timeout, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, err = s.State(timeout); err != nil {
		t.Fatal(err)
	}
	if s.Subscription(timeout, sub.ID, "sync") == nil {
		t.Fatal("overlapping poll")
	}
	check(t, s.Close())
	if _, err = s.State(ctx); err == nil {
		t.Fatal("service still open")
	}
	s = start(t, dir, &testEngine{}, fixed(), time.Hour)
	waitIdle(t, s)
	if st := state(t, s); len(st.Tasks) != 1 || st.Tasks[0].Hash != "hash" {
		t.Fatal(st)
	}
}

func TestScheduledSyncDisableAndDelete(t *testing.T) {
	ctx := t.Context()
	var calls atomic.Int32
	blocked := make(chan struct{})
	f := testFeed{fetch: func(ctx context.Context, _ string) ([]model.Item, error) {
		switch calls.Add(1) {
		case 1:
			return nil, nil
		case 2:
			close(blocked)
			<-ctx.Done()
			return nil, ctx.Err()
		default:
			return []model.Item{episode("new", "hash")}, nil
		}
	}}
	s := start(t, t.TempDir(), &testEngine{}, f, 10*time.Millisecond)
	sub, err := s.Create(ctx, subscription(), false)
	check(t, err)
	select {
	case <-blocked:
	case <-time.After(3 * time.Second):
		t.Fatal("not scheduled")
	}
	check(t, s.Subscription(ctx, sub.ID, "disable"))
	waitIdle(t, s)
	if s.Subscription(ctx, sub.ID, "sync") == nil || calls.Load() != 2 {
		t.Fatal("disabled subscription polled")
	}
	check(t, s.Subscription(ctx, sub.ID, "enable"))
	waitFor(t, func() bool { return len(state(t, s).Tasks) == 1 })
	check(t, s.Subscription(ctx, sub.ID, "delete"))
	if st := state(t, s); len(st.Subscriptions) != 0 || len(st.Tasks) != 1 {
		t.Fatal(st)
	}
}

func TestConcurrentGUIDIsClaimedOnce(t *testing.T) {
	ctx := t.Context()
	entered := make(chan struct{}, 2)
	startFetch := make(chan struct{})
	f := testFeed{
		fetch: func(_ context.Context, url string) ([]model.Item, error) {
			return []model.Item{episode("shared", url)}, nil
		},
		torrent: func(ctx context.Context, url string) ([]byte, error) {
			entered <- struct{}{}
			select {
			case <-startFetch:
				return []byte(url), nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	}
	e := &testEngine{}
	s := start(t, t.TempDir(), e, f, time.Hour)
	for _, name := range []string{"one", "two"} {
		sub := subscription()
		sub.URL += name
		_, err := s.Create(ctx, sub, true)
		check(t, err)
		select {
		case <-entered:
		case <-time.After(3 * time.Second):
			t.Fatal("poll did not start")
		}
	}
	close(startFetch)
	waitIdle(t, s)
	if st := state(t, s); len(st.Tasks) != 1 || e.adds != 1 {
		t.Fatal(st)
	}
}

func TestDamagedTaskIsIsolatedOnRestore(t *testing.T) {
	dir := t.TempDir()
	s := start(t, dir, &testEngine{}, fixed(episode("a", "good"), episode("b", "bad")), time.Hour)
	_, err := s.Create(t.Context(), subscription(), true)
	check(t, err)
	waitIdle(t, s)
	_, err = s.db.Exec("UPDATE tasks SET metadata=? WHERE hash='bad'", []byte("wrong"))
	check(t, err)
	check(t, s.Close())
	e := &testEngine{}
	s = start(t, dir, e, fixed(), time.Hour)
	if st := state(t, s); len(st.Tasks) != 2 || st.Tasks[0].Status != "error" || st.Tasks[1].Status != "downloading" || e.adds != 1 {
		t.Fatal(st)
	}
	if s.Task(t.Context(), "bad", "retry") == nil || e.adds != 1 {
		t.Fatal("accepted mismatched metadata")
	}
}

func TestDatabaseSafety(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := openDB(ctx, dir)
	check(t, err)
	path := filepath.Join(dir, "autoanime.db")
	info, err := os.Stat(path)
	check(t, err)
	// Windows inherits the directory ACL; Go models only its read-only bit.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	if other, err := openDB(ctx, dir); err == nil {
		other.Close()
		t.Fatal("a second owner opened the database")
	}
	_, err = db.Exec("PRAGMA user_version=22")
	check(t, err)
	check(t, db.Close())
	if db, err = openDB(ctx, dir); err == nil {
		db.Close()
		t.Fatal("opened a future schema")
	}
	other := t.TempDir()
	check(t, os.Symlink(path, filepath.Join(other, "autoanime.db")))
	if db, err = openDB(ctx, other); err == nil {
		db.Close()
		t.Fatal("followed symlink")
	}
}
