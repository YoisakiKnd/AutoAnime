package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"autoanime/internal/model"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

var (
	errLibrary  = errors.New("整理失败，请检查媒体库空间、权限、链接支持和下载文件完整性")
	errConflict = errors.New("媒体库中已存在不同的同名文件，未覆盖")
)

type mediaFile struct {
	parts []string
	size  int64
	ext   string
}

// Only a single unambiguous video can safely inherit the episode number of
// its release. Never walk arbitrary directories or guess within a season pack.
func mediaFiles(info *metainfo.Info) ([]mediaFile, error) {
	var video mediaFile
	var subtitles []mediaFile
	for f := range info.UpvertedV1Files() {
		parts := f.PathComponents(info)
		ext := strings.ToLower(filepath.Ext(parts[len(parts)-1]))
		file := mediaFile{parts, f.Length, ext}
		switch ext {
		case ".mkv", ".mp4", ".m4v", ".avi", ".webm", ".ts":
			if video.parts != nil {
				return nil, errors.New("包含多个视频，已保留原文件，请手动整理")
			}
			video = file
		case ".ass", ".ssa", ".srt", ".vtt":
			subtitles = append(subtitles, file)
		}
	}
	if video.size == 0 {
		return nil, errors.New("未找到可整理的正片，请检查原下载目录")
	}
	files := []mediaFile{video}
	name := strings.ToLower(filepath.Join(video.parts...))
	stem := strings.TrimSuffix(name, video.ext)
	seen := map[string]bool{}
	for _, f := range subtitles {
		base := strings.TrimSuffix(strings.ToLower(filepath.Join(f.parts...)), f.ext)
		tag, ok := strings.CutPrefix(base, stem)
		if !ok || f.size == 0 {
			continue
		}
		switch tag {
		case "":
		case ".chs", ".sc", ".zh-hans", ".zh-cn":
			tag = ".zh-Hans"
		case ".cht", ".tc", ".zh-hant", ".zh-tw":
			tag = ".zh-Hant"
		case ".ja", ".en", ".zh":
		default:
			continue
		}
		f.ext = tag + f.ext
		if !seen[f.ext] {
			files = append(files, f)
			seen[f.ext] = true
		}
	}
	return files, nil
}

func (e *Engine) libraryRoot(dir string) (*os.Root, error) {
	if dir == "" {
		return subdir(e.root, "媒体库")
	}
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	before, err := os.Lstat(dir)
	if err != nil || !before.IsDir() {
		return nil, errPath
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	after, err := root.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		root.Close()
		return nil, errPath
	}
	return root, nil
}

func (e *Engine) Organize(ctx context.Context, dir string, t model.Task, data []byte) (string, error) {
	if !safeName(t.Series) || len(t.Series) > 180 || t.Season < 1 || t.Season > 99 || t.Episode < 1 || t.Episode > 9999 || e.Progress(t.Hash).Status != "completed" {
		return "", errLibrary
	}
	spec, _, err := inspect(data, networkPolicy{})
	var info metainfo.Info
	if err != nil || spec.InfoHash.HexString() != t.Hash || bencode.Unmarshal(spec.InfoBytes, &info) != nil {
		return "", errLibrary
	}
	files, err := mediaFiles(&info)
	if err != nil {
		return "", err
	}
	dest, err := e.libraryRoot(dir)
	if err != nil {
		return "", errLibrary
	}
	defer dest.Close()
	show, err := subdir(dest, t.Series)
	if err != nil {
		return "", errLibrary
	}
	defer show.Close()
	season := fmt.Sprintf("Season %02d", t.Season)
	out, err := subdir(show, season)
	if err != nil {
		return "", errLibrary
	}
	defer out.Close()
	stem := fmt.Sprintf("%s - S%02dE%02d", t.Series, t.Season, t.Episode)
	for _, f := range files {
		if err := e.exportFile(ctx, t.Hash, f, out, stem+f.ext); err != nil {
			return "", err
		}
	}
	return filepath.ToSlash(filepath.Join(t.Series, season, stem+files[0].ext)), nil
}

// Open existing source directories one component at a time; never create a
// missing source or follow a symlink. File descriptors stay pinned throughout.
func (e *Engine) exportFile(ctx context.Context, hash string, media mediaFile, out *os.Root, name string) error {
	dir := e.root
	for _, part := range append([]string{hash}, media.parts[:len(media.parts)-1]...) {
		before, err := dir.Lstat(part)
		if err != nil || !before.IsDir() {
			return errLibrary
		}
		child, err := dir.OpenRoot(part)
		if err != nil {
			return errLibrary
		}
		defer child.Close()
		after, err := child.Stat(".")
		if err != nil || !os.SameFile(before, after) {
			return errLibrary
		}
		dir = child
	}
	src, err := regularFile(dir, media.parts[len(media.parts)-1], media.size)
	if err != nil {
		return errLibrary
	}
	defer src.Close()
	if _, err := out.Lstat(name); err == nil {
		// Crash after publication but before committing SQLite, or a subtitle
		// retry: accept an existing copy only if every byte is identical.
		old, err := regularFile(out, name, media.size)
		if err != nil {
			return errConflict
		}
		defer old.Close()
		return transfer(ctx, src, nil, old, media.size)
	} else if !errors.Is(err, os.ErrNotExist) {
		return errLibrary
	}
	// Publish a *separate* copy atomically without overwriting a race winner.
	// Linking the BT file itself would defeat storage's single-link invariant.
	tmp := ".autoanime-" + rand.Text() + ".part"
	dst, err := out.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return errLibrary
	}
	defer out.Remove(tmp)
	err = transfer(ctx, src, dst, nil, media.size)
	if err == nil {
		err = dst.Sync()
	}
	if closeErr := dst.Close(); err != nil || closeErr != nil {
		return errLibrary
	}
	if err := out.Link(tmp, name); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errConflict
		}
		return errLibrary
	}
	return nil
}

func regularFile(dir *os.Root, name string, size int64) (*os.File, error) {
	before, err := dir.Lstat(name)
	if err != nil || !before.Mode().IsRegular() {
		return nil, errPath
	}
	f, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	stat, err := f.Stat()
	if err != nil || stat.Size() != size || !os.SameFile(before, stat) || linked(f, stat) {
		f.Close()
		return nil, errPath
	}
	return f, nil
}

func transfer(ctx context.Context, src, dst, compare *os.File, size int64) error {
	buf := make([]byte, 256<<10)
	var prior []byte
	if compare != nil {
		prior = make([]byte, len(buf))
	}
	for size > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		chunk := buf[:min(size, int64(len(buf)))]
		if _, err := io.ReadFull(src, chunk); err != nil {
			return errLibrary
		}
		if compare != nil {
			if _, err := io.ReadFull(compare, prior[:len(chunk)]); err != nil || !bytes.Equal(chunk, prior[:len(chunk)]) {
				return errConflict
			}
		} else if _, err := dst.Write(chunk); err != nil {
			return errLibrary
		}
		size -= int64(len(chunk))
	}
	return nil
}
