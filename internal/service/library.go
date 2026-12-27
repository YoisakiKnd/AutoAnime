package service

import (
	"context"
	"errors"
	"log"
	"time"

	"autoanime/internal/model"
)

type organizer interface {
	Organize(context.Context, string, model.Task, []byte) (string, error)
}

// One worker per server. Never hold a DB cursor or an engine lock during a
// copy. A shutdown leaves the intent pending; the engine rechecks it on boot.
func (s *Service) libraryWorker(media organizer, dir string) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		case <-s.organizeWake:
		}
		if err := s.organizeCompleted(media, dir); err != nil {
			if s.ctx.Err() != nil {
				return
			}
			log.Printf("无法处理媒体库队列：%v", storageError(err))
		}
	}
}

func (s *Service) organizeCompleted(media organizer, dir string) error {
	ctx := s.ctx
	rows, err := s.db.QueryContext(ctx, `SELECT hash,series,season,episode FROM tasks WHERE series<>'' AND library_path='' AND library_error='' AND add_error='' ORDER BY rowid`)
	if err != nil {
		return err
	}
	var jobs []model.Task
	for rows.Next() {
		var t model.Task
		if err := rows.Scan(&t.Hash, &t.Series, &t.Season, &t.Episode); err != nil {
			rows.Close()
			return err
		}
		jobs = append(jobs, t)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, t := range jobs {
		if s.engine.Progress(t.Hash).Status != "completed" {
			continue
		}
		var data []byte
		if err = s.db.QueryRowContext(ctx, "SELECT metadata FROM tasks WHERE hash=?", t.Hash).Scan(&data); err != nil {
			return err
		}
		path, copyErr := media.Organize(ctx, dir, t, data)
		msg := ""
		if copyErr != nil {
			msg = copyErr.Error()
		}
		if _, err = s.db.ExecContext(ctx, "UPDATE tasks SET library_path=?,library_error=? WHERE hash=?", path, msg, t.Hash); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) retryLibrary(ctx context.Context, hash string) error {
	res, err := s.db.ExecContext(ctx, "UPDATE tasks SET library_error='' WHERE hash=? AND series<>'' AND library_path='' AND library_error<>''", hash)
	if err != nil {
		return storageError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return storageError(err)
	}
	if n == 0 {
		return errors.New("该任务没有待重试的整理操作")
	}
	select {
	case s.organizeWake <- struct{}{}:
	default:
	}
	return nil
}
