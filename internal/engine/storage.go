package engine

import (
	"context"
	"errors"
	"io"
	"os"
	"sync/atomic"

	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/segments"
	"github.com/anacrolix/torrent/storage"
)

// Use pinned file descriptors, not paths checked once and reopened later by
// name. Each os.Root is confined to one directory; check identity as well so
// that even a symlink pointing inside downloads cannot alias another task.
func subdir(parent *os.Root, name string) (*os.Root, error) {
	if err := parent.Mkdir(name, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	before, err := parent.Lstat(name)
	if err != nil || !before.IsDir() {
		return nil, errPath
	}
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	after, err := dir.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		dir.Close()
		return nil, errPath
	}
	return dir, nil
}

func openFile(dir *os.Root, path []string, length int64) (*os.File, os.FileInfo, error) {
	for _, name := range path[:len(path)-1] {
		child, err := subdir(dir, name)
		if err != nil {
			return nil, nil, err
		}
		defer child.Close()
		dir = child
	}
	name := path[len(path)-1]
	flags := os.O_RDWR
	before, err := dir.Lstat(name)
	switch {
	case errors.Is(err, os.ErrNotExist):
		flags |= os.O_CREATE | os.O_EXCL
	case err != nil:
		return nil, nil, err
	case !before.Mode().IsRegular():
		return nil, nil, errPath
	}
	f, err := dir.OpenFile(name, flags, 0644)
	if err != nil {
		return nil, nil, err
	}
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > length || linked(f, stat) || (before != nil && !os.SameFile(before, stat)) {
		f.Close()
		return nil, nil, errPath
	}
	return f, stat, nil
}

type disk struct {
	root   *os.Root
	failed atomic.Bool
}

func (d *disk) OpenTorrent(_ context.Context, info *metainfo.Info, hash metainfo.Hash) (storage.TorrentImpl, error) {
	dir, err := subdir(d.root, hash.HexString())
	if err != nil {
		return storage.TorrentImpl{}, err
	}
	defer dir.Close()
	files := &fileSet{index: info.FileSegmentsIndex(), disk: d}
	var stats []os.FileInfo
	for fi := range info.UpvertedV1Files() {
		f, stat, err := openFile(dir, fi.PathComponents(info), fi.Length)
		if err != nil {
			files.close()
			return storage.TorrentImpl{}, err
		}
		files.handles = append(files.handles, f)
		for _, prev := range stats {
			if os.SameFile(prev, stat) {
				files.close()
				return storage.TorrentImpl{}, errPath
			}
		}
		stats = append(stats, stat)
	}
	// No persistent "complete" flag: even files of the right size must pass
	// anacrolix's hash check again after restart or resume.
	pieces := make([]piece, info.NumPieces())
	for i := range pieces {
		p := info.Piece(i)
		pieces[i] = piece{files: files, offset: p.Offset()}
		for j, part := range files.index.LocateIter(segments.Extent{Start: p.Offset(), Length: p.Length()}) {
			if stats[j].Size() < part.Start+part.Length {
				pieces[i].MarkNotComplete()
				break
			}
		}
	}
	return storage.TorrentImpl{
		Piece: func(p metainfo.Piece) storage.PieceImpl { return &pieces[p.Index()] },
		Close: files.close,
	}, nil
}

type fileSet struct {
	*disk
	index   segments.Index
	handles []*os.File
}

func (fs *fileSet) close() error {
	var result error
	for _, f := range fs.handles {
		if err := f.Close(); err != nil {
			fs.failed.Store(true)
			result = errors.Join(result, err)
		}
	}
	return result
}

type piece struct {
	files  *fileSet
	offset int64
	state  atomic.Int32 // unknown (0), missing (-1), verified (1)
}

func (p *piece) Completion() storage.Completion {
	v := p.state.Load()
	return storage.Completion{Ok: v != 0, Complete: v == 1}
}
func (p *piece) MarkComplete() error    { p.state.Store(1); return nil }
func (p *piece) MarkNotComplete() error { p.state.Store(-1); return nil }
func (p *piece) ReadAt(b []byte, off int64) (int, error) {
	return p.transfer(b, off, (*os.File).ReadAt)
}
func (p *piece) WriteAt(b []byte, off int64) (int, error) {
	return p.transfer(b, off, (*os.File).WriteAt)
}

// A v1 piece may span several files, including empty ones.
func (p *piece) transfer(b []byte, off int64, op func(*os.File, []byte, int64) (int, error)) (int, error) {
	n := 0
	for i, part := range p.files.index.LocateIter(segments.Extent{Start: p.offset + off, Length: int64(len(b))}) {
		count, err := op(p.files.handles[i], b[n:n+int(part.Length)], part.Start)
		n += count
		if err != nil {
			if err != io.EOF {
				p.files.failed.Store(true)
			}
			return n, err
		}
	}
	if n != len(b) {
		return n, io.ErrUnexpectedEOF
	}
	return n, nil
}
