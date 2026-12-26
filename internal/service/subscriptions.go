package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"autoanime/internal/feed"
	"autoanime/internal/model"
)

func (s *Service) Preview(ctx context.Context, sub model.Subscription) ([]model.Item, error) {
	ctx, done, err := s.enter(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	return s.matches(ctx, sub)
}

func (s *Service) matches(ctx context.Context, sub model.Subscription) ([]model.Item, error) {
	sub.URL = strings.TrimSpace(sub.URL)
	if sub.URL == "" || len(sub.URL) > 8192 {
		return nil, errors.New("请填写有效的订阅地址（最多 8192 字节）")
	}
	if len(sub.Include) > 1024 || len(sub.Exclude) > 1024 {
		return nil, errors.New("每条过滤规则最多 1024 字节")
	}
	// Check even when the feed is empty; reject invalid filters before dialing.
	if _, err := feed.Match(sub, ""); err != nil {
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
		ok, err := feed.Match(sub, item.Title)
		if err != nil {
			return nil, err
		}
		if ok {
			matched = append(matched, item)
		}
	}
	return matched, nil
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Service) Create(ctx context.Context, input model.Subscription, backfill bool) (model.Subscription, error) {
	ctx, done, err := s.enter(ctx)
	if err != nil {
		return model.Subscription{}, err
	}
	defer done()
	sub := model.Subscription{Name: strings.TrimSpace(input.Name), URL: strings.TrimSpace(input.URL), Include: input.Include, Exclude: input.Exclude, Enabled: true}
	if sub.Name == "" || len(sub.Name) > 256 {
		return model.Subscription{}, errors.New("请填写订阅名称（最多 256 字节）")
	}
	items, err := s.matches(ctx, sub)
	if err != nil {
		return model.Subscription{}, err
	}
	sub.LastCheck = now()
	if err = s.stage(ctx, &sub, items, backfill); err != nil {
		return model.Subscription{}, storageError(err)
	}
	if backfill && len(items) > 0 {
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

// One owner per subscription. The slot bounds concurrent background requests;
// the mutex is released before waiting for either a slot or the network.
func (s *Service) poll(ctx context.Context, id int64, fetch, async bool) error {
	s.mu.Lock()
	if s.active[id] != nil {
		s.mu.Unlock()
		return errors.New("该订阅正在同步，请稍后再试")
	}
	ctx, cancel := context.WithCancel(ctx)
	s.active[id] = cancel
	s.mu.Unlock()
	run := func() error {
		defer func() {
			cancel()
			s.mu.Lock()
			delete(s.active, id)
			s.mu.Unlock()
		}()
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
		} else if err = s.stage(ctx, &sub, items, true); err != nil {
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
