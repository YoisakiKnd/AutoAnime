// Package service owns subscriptions, durable download intents and polling.
package service

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"autoanime/internal/engine"
	"autoanime/internal/feed"
	"autoanime/internal/model"
)

type Config struct {
	DataDir     string
	DownloadDir string
	LibraryDir  string
	Interval    time.Duration
}

type downloader interface {
	Limit() int
	SetLimit(int)
	Add([]byte, bool) error
	Pause(string) error
	Resume(string) error
	Progress(string) model.Progress
}

type source interface {
	Fetch(context.Context, string) ([]model.Item, error)
	Torrent(context.Context, string) ([]byte, error)
}

type Service struct {
	db           *sql.DB
	engine       downloader
	feed         source
	inspect      func([]byte) (string, error)
	ctx          context.Context
	cancel       context.CancelFunc
	closeOnce    sync.Once
	closeErr     error
	wg           sync.WaitGroup
	mu           sync.Mutex // admission and ownership of active polls, never network I/O
	active       map[int64]context.CancelFunc
	slots        chan struct{}
	commands     sync.Mutex // serialize engine mutations with their durable state
	organizeWake chan struct{}
	settingsMu   sync.RWMutex
	settings     model.Settings
	defaults     model.Runtime
	interval     time.Duration
	reschedule   chan struct{}
}

func Open(ctx context.Context, cfg Config, e *engine.Engine, f *feed.Client) (*Service, error) {
	if e == nil || f == nil {
		return nil, errors.New("缺少下载引擎或订阅客户端")
	}
	return open(ctx, cfg, e, f, engine.Inspect)
}

func open(ctx context.Context, cfg Config, e downloader, f source, inspect func([]byte) (string, error)) (*Service, error) {
	if cfg.Interval <= 0 {
		return nil, errors.New("同步间隔必须大于零")
	}
	db, err := openDB(ctx, cfg.DataDir)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	s := &Service{
		db: db, engine: e, feed: f, inspect: inspect,
		ctx: ctx, cancel: cancel,
		active: make(map[int64]context.CancelFunc), slots: make(chan struct{}, 4),
		organizeWake: make(chan struct{}, 1),
		reschedule:   make(chan struct{}, 1),
		interval:     cfg.Interval,
	}
	if err = s.initSettings(ctx, cfg); err == nil {
		err = s.restore(ctx)
	}
	if err == nil {
		err = s.schedule(true)
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	if media, ok := e.(organizer); ok {
		s.wg.Go(func() { s.libraryWorker(media, cfg.LibraryDir) })
	}
	s.wg.Go(func() {
		ticker := time.NewTicker(s.period())
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.schedule(false)
			case <-s.reschedule:
				ticker.Reset(s.period())
			}
		}
	})
	return s, nil
}

// enter ties an API call to both its request and the service lifetime. All
// asynchronous work is launched by an already registered call or the ticker.
func (s *Service) enter(ctx context.Context) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return nil, nil, errors.New("服务已停止")
	}
	s.wg.Add(1)
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	return ctx, func() { stop(); cancel(); s.wg.Done() }, nil
}

// Close drains polls and outstanding API calls. The caller owns the engine
// and may safely close it afterwards.
func (s *Service) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.cancel()
		s.mu.Unlock()
		s.wg.Wait()
		s.closeErr = s.db.Close()
	})
	return s.closeErr
}

// DB/driver errors can contain paths or SQL. Do not expose them via the API.
func storageError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errors.New("操作已取消或超时")
	}
	return errors.New("读写数据失败，请检查数据目录权限与剩余空间")
}

func (s *Service) State(ctx context.Context) (model.State, error) {
	ctx, done, err := s.enter(ctx)
	if err != nil {
		return model.State{}, err
	}
	defer done()
	subs, err := s.subscriptions(ctx)
	if err != nil {
		return model.State{}, storageError(err)
	}
	tasks, err := s.tasks(ctx)
	if err != nil {
		return model.State{}, storageError(err)
	}
	for i := range tasks {
		t := &tasks[i]
		if t.Error != "" {
			t.Status = "error"
			continue
		}
		p := s.engine.Progress(t.Hash)
		t.Status, t.Error, t.Size, t.Downloaded, t.Speed = p.Status, p.Error, p.Size, p.Downloaded, p.Speed
		if t.Status == "" { // persisted, about to enter Add
			t.Status = "queued"
		}
	}
	s.settingsMu.RLock()
	defer s.settingsMu.RUnlock()
	return model.State{Subscriptions: subs, Tasks: tasks, Settings: s.settings, Runtime: s.defaults}, nil
}

// On startup retry unfinished metadata work without fetching entire feeds.
// Subsequent ticks poll all enabled subscriptions, skipping in-flight ones.
func (s *Service) schedule(unfinished bool) error {
	query := "SELECT id FROM subscriptions WHERE enabled"
	if unfinished {
		query += " AND id IN (SELECT subscription_id FROM entries WHERE url<>'')"
	}
	rows, err := s.db.QueryContext(s.ctx, query)
	if err != nil {
		return err
	}
	var ids []int64
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		s.poll(s.ctx, id, !unfinished, true)
	}
	return nil
}
