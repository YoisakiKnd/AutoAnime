package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"autoanime/internal/model"
)

func (s *Service) enqueue(ctx context.Context, id int64, item model.Item) error {
	data, err := s.feed.Torrent(ctx, item.URL)
	if err != nil {
		return err
	}
	hash, err := s.inspect(data)
	if err != nil {
		return err
	}
	s.commands.Lock()
	defer s.commands.Unlock()
	created, err := s.accept(ctx, id, item, hash, data)
	if err != nil {
		return storageError(err)
	}
	if !created {
		return nil
	}
	if err = s.engine.Add(data, false); err != nil {
		if dbErr := s.setError(s.ctx, hash, err.Error()); dbErr != nil {
			return storageError(dbErr)
		}
		return err
	}
	return nil
}

func (s *Service) setError(ctx context.Context, hash, message string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE tasks SET add_error=? WHERE hash=?", message, hash)
	return err
}

func (s *Service) addSaved(hash string, data []byte, paused bool) error {
	stored, err := s.inspect(data)
	if err != nil || stored != hash {
		return errors.New("保存的种子元信息无效或与任务不符")
	}
	return s.engine.Add(data, paused)
}

// Load one metadata blob at a time. A bad task must not prevent the service
// from opening or the remaining tasks from being restored.
func (s *Service) restore(ctx context.Context) error {
	tasks, err := s.tasks(ctx)
	if err != nil {
		return err
	}
	for _, task := range tasks {
		var paused bool
		var data []byte
		if err = s.db.QueryRowContext(ctx, "SELECT metadata,paused FROM tasks WHERE hash=?", task.Hash).Scan(&data, &paused); err != nil {
			return err
		}
		message := ""
		if err = s.addSaved(task.Hash, data, paused); err != nil {
			message = err.Error()
		}
		if message != task.Error {
			if err = s.setError(ctx, task.Hash, message); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) Task(ctx context.Context, hash, action string) error {
	ctx, done, err := s.enter(ctx)
	if err != nil {
		return err
	}
	defer done()
	hash = strings.ToLower(hash)
	if action == "organize" {
		return s.retryLibrary(ctx, hash)
	}
	if action != "pause" && action != "resume" && action != "retry" {
		return errors.New("不支持的下载操作")
	}
	s.commands.Lock()
	defer s.commands.Unlock()
	var addError string
	err = s.db.QueryRowContext(ctx, "SELECT add_error FROM tasks WHERE hash=?", hash).Scan(&addError)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("下载任务不存在")
	}
	if err != nil {
		return storageError(err)
	}
	paused := action == "pause"
	switch {
	case addError != "":
		// An Add failure means the engine never took ownership of the hash.
		var data []byte
		if err = s.db.QueryRowContext(ctx, "SELECT metadata FROM tasks WHERE hash=?", hash).Scan(&data); err != nil {
			return storageError(err)
		}
		err = s.addSaved(hash, data, paused)
		if err != nil {
			if dbErr := s.setError(s.ctx, hash, err.Error()); dbErr != nil {
				return storageError(dbErr)
			}
		}
	case paused:
		err = s.engine.Pause(hash)
		// Pause is a no-op if the download already completed.
		paused = s.engine.Progress(hash).Status == "paused"
	default:
		err = s.engine.Resume(hash)
	}
	if err != nil {
		return err
	}
	// Once the engine accepted the command, persist it even on client disconnect.
	_, err = s.db.ExecContext(context.WithoutCancel(ctx), "UPDATE tasks SET paused=?,add_error='' WHERE hash=?", paused, hash)
	return storageError(err)
}
