package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"autoanime/internal/engine"
	"autoanime/internal/feed"
	"autoanime/internal/model"
)

func (s *Service) Preview(ctx context.Context, sub model.Subscription) ([]model.Item, error) {
	return s.Releases(ctx, sub, false)
}

func (s *Service) Releases(ctx context.Context, sub model.Subscription, all bool) ([]model.Item, error) {
	ctx, done, err := s.enter(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	items, err := s.snapshot(ctx, sub, all)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, storageError(err)
	}
	defer tx.Rollback()
	if err = markTaken(ctx, tx, sub, items, false); err != nil {
		return nil, storageError(err)
	}
	return items, nil
}

func (s *Service) Files(ctx context.Context, req model.FileRequest) ([]model.TorrentFile, error) {
	ctx, done, err := s.enter(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	if len(req.Key) != 32 {
		return nil, errSelection
	}
	items, err := s.matches(ctx, model.Subscription{URL: req.URL})
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.Key != req.Key {
			continue
		}
		data, err := s.feed.Torrent(ctx, it.URL)
		if err != nil {
			return nil, err
		}
		return engine.Files(data)
	}
	return nil, errors.New("这条发布已变化，请刷新预览")
}

func (s *Service) matches(ctx context.Context, sub model.Subscription) ([]model.Item, error) {
	return s.snapshot(ctx, sub, false)
}

func (s *Service) snapshot(ctx context.Context, sub model.Subscription, all bool) ([]model.Item, error) {
	sub.URL = strings.TrimSpace(sub.URL)
	if sub.URL == "" || len(sub.URL) > 8192 {
		return nil, errors.New("请填写有效的订阅地址（最多 8192 字节）")
	}
	if len(sub.Include) > 1024 || len(sub.Exclude) > 1024 {
		return nil, errors.New("每条过滤规则最多 1024 字节")
	}
	// Check even when the feed is empty; reject invalid filters before dialing.
	if err := feed.ValidateRule(sub.Rule); err != nil {
		return nil, err
	}
	filter, err := feed.CompileFilter(sub)
	if err != nil {
		return nil, err
	}
	items, err := s.feed.Fetch(ctx, sub.URL)
	if err != nil {
		return nil, err
	}
	matched := make([]model.Item, 0, len(items))
	for _, item := range items {
		if ctx.Err() != nil {
			return nil, storageError(ctx.Err())
		}
		item.Excluded = !filter(item.Title)
		if item.Excluded && !all {
			continue
		}
		if feed.Select(&item, sub.Rule) || all {
			matched = append(matched, item)
		}
	}
	return matched, nil
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Service) Create(ctx context.Context, input model.Subscription, backfill bool) (model.Subscription, error) {
	return s.Save(ctx, 0, model.SaveRequest{Subscription: input, Backfill: backfill})
}

// Save always fetches a fresh snapshot. Selection keys resolve only within
// that filtered feed; the client never supplies a metadata URL or task hash.
func (s *Service) Save(ctx context.Context, id int64, req model.SaveRequest) (model.Subscription, error) {
	ctx, done, err := s.enter(ctx)
	if err != nil {
		return model.Subscription{}, err
	}
	defer done()
	if len(req.Selected) > 0 && req.Backfill || len(req.Selected) > 512 {
		return model.Subscription{}, errSelection
	}
	input := req.Subscription
	sub := model.Subscription{ID: id, Name: strings.TrimSpace(input.Name), URL: strings.TrimSpace(input.URL), Include: input.Include, Exclude: input.Exclude, Enabled: true, Rule: input.Rule}
	if sub.Name == "" || len(sub.Name) > 256 {
		return model.Subscription{}, errors.New("请填写订阅名称（最多 256 字节）")
	}
	var release func()
	if id != 0 {
		ctx, release, err = s.claim(ctx, id)
		if err != nil {
			return model.Subscription{}, err
		}
		defer func() {
			if release != nil {
				release()
			}
		}()
	}
	items, err := s.matches(ctx, sub)
	if err != nil {
		return model.Subscription{}, err
	}
	sub.LastCheck = now()
	if err = s.stage(ctx, &sub, items, &req); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Subscription{}, errors.New("订阅不存在")
		}
		if errors.Is(err, errSelection) {
			return model.Subscription{}, errSelection
		}
		return model.Subscription{}, storageError(err)
	}
	if release != nil {
		release()
		release = nil
	}
	if sub.Enabled && (req.Backfill || len(req.Selected) > 0) && len(items) > 0 {
		s.poll(s.ctx, sub.ID, false, true)
	}
	return sub, nil
}

func (s *Service) Subscription(ctx context.Context, id int64, action string) error {
	ctx, done, err := s.enter(ctx)
	if err != nil {
		return err
	}
	defer done()
	if action == "sync" {
		return s.poll(ctx, id, true, false)
	}
	var query string
	switch action {
	case "enable":
		query = "UPDATE subscriptions SET enabled=1 WHERE id=?"
	case "disable":
		query = "UPDATE subscriptions SET enabled=0 WHERE id=?"
	case "delete":
		query = "DELETE FROM subscriptions WHERE id=?"
	default:
		return errors.New("不支持的订阅操作")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.ExecContext(ctx, query, id)
	if err != nil {
		return storageError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return storageError(err)
	}
	if n == 0 {
		return errors.New("订阅不存在")
	}
	if cancel := s.active[id]; cancel != nil && action != "enable" {
		cancel()
	}
	return nil
}

// A rule edit and a poll must never stage competing snapshots.
func (s *Service) claim(ctx context.Context, id int64) (context.Context, func(), error) {
	s.mu.Lock()
	if s.active[id] != nil {
		s.mu.Unlock()
		return nil, nil, errors.New("该订阅正在同步，请稍后再试")
	}
	ctx, cancel := context.WithCancel(ctx)
	s.active[id] = cancel
	s.mu.Unlock()
	return ctx, func() {
		cancel()
		s.mu.Lock()
		delete(s.active, id)
		s.mu.Unlock()
	}, nil
}

func (s *Service) poll(ctx context.Context, id int64, fetch, async bool) error {
	ctx, release, err := s.claim(ctx, id)
	if err != nil {
		return err
	}
	run := func() error {
		defer release()
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		case <-ctx.Done():
			return storageError(ctx.Err())
		}
		return s.syncOne(ctx, id, fetch)
	}
	if async {
		s.wg.Go(func() { run() })
		return nil
	}
	return run()
}

func (s *Service) syncOne(ctx context.Context, id int64, fetch bool) error {
	sub, err := scanSub(s.db.QueryRowContext(ctx, selectSubscriptions+" WHERE id=?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("订阅不存在")
	}
	if err != nil {
		return storageError(err)
	}
	if !sub.Enabled {
		return errors.New("请先启用该订阅")
	}
	var failure error
	if fetch {
		items, err := s.matches(ctx, sub)
		if err != nil {
			failure = err
		} else if err = s.stage(ctx, &sub, items, nil); err != nil {
			failure = storageError(err)
		}
	}
	// Previously staged items can be retried even if they fell off the RSS list.
	if err = s.drain(ctx, id); err != nil && failure == nil {
		failure = err
	}
	message := ""
	if failure != nil {
		message = failure.Error()
	}
	if _, err = s.db.ExecContext(ctx, "UPDATE subscriptions SET last_check=?,last_error=? WHERE id=?", now(), message, id); err != nil {
		return storageError(err)
	}
	return failure
}

func (s *Service) drain(ctx context.Context, id int64) error {
	items, err := s.pending(ctx, id)
	if err != nil {
		return storageError(err)
	}
	var first error
	failures := 0
	for _, item := range items {
		if ctx.Err() != nil {
			return storageError(ctx.Err())
		}
		if err = s.enqueue(ctx, id, item); err != nil {
			if first == nil {
				first = err
			}
			failures++
		}
	}
	if first != nil {
		return fmt.Errorf("%d 项处理失败：%w", failures, first)
	}
	return nil
}
