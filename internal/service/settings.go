package service

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"autoanime/internal/feed"
	"autoanime/internal/model"
)

func validateSettings(v model.Settings) error {
	if v.IntervalMinutes < 0 || v.IntervalMinutes > 1440 || v.MaxActive < 0 || v.MaxActive > 32 {
		return errors.New("检查间隔为 1–1440 分钟，并发下载为 1–32，填 0 可跟随启动参数")
	}
	if len(v.Include) > 1024 || len(v.Exclude) > 1024 {
		return errors.New("每条过滤规则最多 1024 字节")
	}
	var sub model.Subscription
	v.Apply(&sub)
	if err := feed.ValidateRule(sub.Rule); err != nil {
		return err
	}
	_, err := feed.CompileFilter(sub)
	return err
}

func (s *Service) initSettings(ctx context.Context, cfg Config) error {
	s.defaults = model.Runtime{Interval: cfg.Interval.String(), MaxActive: s.engine.Limit(), Downloads: cfg.DownloadDir, Library: cfg.LibraryDir}
	if s.defaults.Library == "" && cfg.DownloadDir != "" {
		s.defaults.Library = filepath.Join(cfg.DownloadDir, "媒体库")
	}
	var raw string
	if err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE id=1").Scan(&raw); err != nil {
		return storageError(err)
	}
	if json.Unmarshal([]byte(raw), &s.settings) != nil || validateSettings(s.settings) != nil {
		return errors.New("设置无效，请检查数据库备份")
	}
	if s.settings.MaxActive != 0 {
		s.engine.SetLimit(s.settings.MaxActive)
	}
	return nil
}

func (s *Service) period() time.Duration {
	s.settingsMu.RLock()
	defer s.settingsMu.RUnlock()
	if s.settings.IntervalMinutes == 0 {
		return s.interval
	}
	return time.Duration(s.settings.IntervalMinutes) * time.Minute
}

func (s *Service) SaveSettings(ctx context.Context, v model.Settings) error {
	ctx, done, err := s.enter(ctx)
	if err != nil {
		return err
	}
	defer done()
	if err = validateSettings(v); err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return storageError(err)
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	if _, err = s.db.ExecContext(ctx, "UPDATE settings SET value=? WHERE id=1", string(data)); err != nil {
		return storageError(err)
	}
	old := s.settings
	s.settings = v
	if old.MaxActive != v.MaxActive {
		limit := v.MaxActive
		if limit == 0 {
			limit = s.defaults.MaxActive
		}
		s.engine.SetLimit(limit)
	}
	if old.IntervalMinutes != v.IntervalMinutes {
		select {
		case s.reschedule <- struct{}{}:
		default:
		}
	}
	return nil
}
