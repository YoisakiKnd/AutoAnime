// Package engine downloads validated v1 torrents through an embedded BitTorrent client.
package engine

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"autoanime/internal/model"

	"github.com/anacrolix/torrent"
)

var (
	errClosed  = errors.New("下载引擎已关闭")
	errUnknown = errors.New("找不到下载任务")
	errStorage = errors.New("无法打开下载文件，请检查目录权限、路径冲突及符号链接")
)

// Engine serializes queue changes, including dropping a handle before another
// torrent can occupy its slot. Paused/queued jobs own no files or peer sessions.
type Engine struct {
	mu            sync.Mutex
	root          *os.Root
	policy        networkPolicy
	client        *torrent.Client
	limit         int
	jobs          map[string]*job
	queue         []*job
	active        map[*job]bool
	metadataBytes int
	stop          chan struct{}
	done          chan struct{}
	closed        bool
}

type job struct {
	progress      model.Progress
	spec          *torrent.TorrentSpec
	metadataBytes int
	handle        *torrent.Torrent
	disk          *disk
	resumePeers   []torrent.PeerInfo
	sampled       time.Time
	bytesRead     int64
}

func New(downloads string, maxActive int) (*Engine, error) {
	return newEngine(downloads, maxActive, false)
}

// NewLoopbackForTest is for offline integration tests only. No DHT, multicast,
// external trackers or public peers. This is deliberately not a runtime flag.
func NewLoopbackForTest(downloads string, maxActive int) (*Engine, error) {
	return newEngine(downloads, maxActive, true)
}

func newEngine(downloads string, maxActive int, loopback bool) (*Engine, error) {
	if maxActive <= 0 {
		return nil, errors.New("并发下载数必须大于零")
	}
	if downloads == "" {
		return nil, errStorage
	}
	downloads = filepath.Clean(downloads)
	if err := os.MkdirAll(downloads, 0755); err != nil {
		return nil, errStorage
	}
	stat, err := os.Lstat(downloads)
	if err != nil || !stat.IsDir() {
		return nil, errStorage
	}
	root, err := os.OpenRoot(downloads)
	if err != nil {
		return nil, errStorage
	}
	if opened, err := root.Stat("."); err != nil || !os.SameFile(stat, opened) {
		root.Close()
		return nil, errStorage
	}
	policy := newPolicy(loopback)
	cfg := policy.config()
	cfg.DefaultStorage = &disk{root: root}
	client, err := torrent.NewClient(cfg)
	if err != nil {
		root.Close()
		return nil, errors.New("无法启动 BT 客户端，请检查网络和监听权限")
	}
	e := &Engine{
		root: root, policy: policy, client: client, limit: maxActive,
		jobs: make(map[string]*job), active: make(map[*job]bool),
		stop: make(chan struct{}), done: make(chan struct{}),
	}
	go e.monitor()
	return e, nil
}

// Add is idempotent by infohash; rediscovery cannot unpause a job.
func (e *Engine) Add(data []byte, paused bool) error {
	spec, size, err := inspect(data, e.policy)
	if err != nil {
		return err
	}
	hash := spec.InfoHash.HexString()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errClosed
	}
	if e.jobs[hash] != nil {
		return nil
	}
	if e.metadataBytes+len(data) > 128<<20 {
		return errors.New("待下载种子元数据过多，请稍后重试")
	}
	j := &job{spec: spec, metadataBytes: len(data), progress: model.Progress{Size: size, Status: "paused"}}
	if !paused {
		if err := e.enqueue(j); err != nil {
			return err
		}
	}
	e.metadataBytes += j.metadataBytes
	e.jobs[hash] = j
	return nil
}

// SetLimit promotes waiting tasks immediately when there is room. Lowering
// the cap does not interrupt active transfers or change their pause state.
func (e *Engine) SetLimit(limit int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.closed && limit > 0 {
		e.limit = limit
		e.fill()
	}
}

func (e *Engine) Limit() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.limit
}

func (e *Engine) enqueue(j *job) error {
	j.progress.Status = "queued"
	j.progress.Error = ""
	if len(e.active) < e.limit {
		return e.start(j)
	}
	e.queue = append(e.queue, j)
	return nil
}

func (e *Engine) start(j *job) error {
	d := &disk{root: e.root}
	spec := *j.spec
	spec.Storage = d
	handle, _, err := e.client.AddTorrentSpec(&spec)
	if err != nil {
		j.progress.Status = "error"
		j.progress.Error = errStorage.Error()
		return errStorage
	}
	j.handle = handle
	j.disk = d
	j.sampled = time.Now()
	j.bytesRead = 0
	j.progress.Status = "downloading"
	e.active[j] = true
	handle.DownloadAll()
	if len(j.resumePeers) != 0 {
		// AddPeers applies the client's IP blocklist just like tracker discovery.
		handle.AddPeers(j.resumePeers)
		j.resumePeers = nil
	}
	return nil
}

func (e *Engine) fill() {
	for len(e.active) < e.limit && len(e.queue) > 0 {
		j := e.queue[0]
		e.queue[0] = nil
		e.queue = e.queue[1:]
		// Background open failures remain visible in Progress and retryable.
		e.start(j)
	}
}

func (e *Engine) drop(j *job, status string) {
	j.progress.Downloaded = j.handle.BytesCompleted()
	j.handle.Drop()
	delete(e.active, j)
	if j.disk.failed.Load() {
		status = "error"
		j.progress.Error = "下载文件读写失败，请检查磁盘空间与权限"
	}
	if status == "completed" {
		j.progress.Downloaded = j.progress.Size
		e.metadataBytes -= j.metadataBytes
		j.spec = nil
	}
	j.handle = nil
	j.disk = nil
	j.progress.Status = status
	j.progress.Speed = 0
}

func (e *Engine) Pause(hash string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errClosed
	}
	j := e.jobs[hash]
	if j == nil {
		return errUnknown
	}
	switch j.progress.Status {
	case "downloading":
		// Drop forgets peer addresses, and the next tracker response can be
		// minutes away. Keep only a few dialable peers in memory for resume.
		// KnownSwarm lists active connections last. Incoming ports may be ephemeral.
		for _, peer := range slices.Backward(j.handle.KnownSwarm()) {
			if peer.Source == torrent.PeerSourceIncoming || peer.Addr == nil {
				continue
			}
			j.resumePeers = append(j.resumePeers, peer)
			if len(j.resumePeers) == 16 {
				break
			}
		}
		e.drop(j, "paused")
		e.fill()
	case "queued":
		i := slices.Index(e.queue, j)
		e.queue = slices.Delete(e.queue, i, i+1)
		j.progress.Status = "paused"
	case "error":
		j.progress.Status = "paused"
		j.progress.Error = ""
	}
	return nil
}

func (e *Engine) Resume(hash string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errClosed
	}
	j := e.jobs[hash]
	if j == nil {
		return errUnknown
	}
	if j.progress.Status == "paused" || j.progress.Status == "error" {
		return e.enqueue(j)
	}
	return nil
}

func (e *Engine) Progress(hash string) model.Progress {
	e.mu.Lock()
	defer e.mu.Unlock()
	if j := e.jobs[hash]; j != nil {
		return j.progress
	}
	return model.Progress{}
}

func (e *Engine) monitor() {
	defer close(e.done)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-e.stop:
			return
		case <-ticker.C:
			e.mu.Lock()
			if !e.closed {
				e.sample()
			}
			e.mu.Unlock()
		}
	}
}

func (e *Engine) sample() {
	for j := range e.active {
		// BytesCompleted also includes unverified chunks; never report success
		// or release the slot until all hashes have been verified.
		if j.disk.failed.Load() || j.handle.Complete().Bool() {
			e.drop(j, "completed")
			continue
		}
		j.progress.Downloaded = j.handle.BytesCompleted()
		now := time.Now()
		if elapsed := now.Sub(j.sampled); elapsed >= time.Second {
			stats := j.handle.Stats()
			n := stats.BytesReadData.Int64()
			j.progress.Speed = int64(float64(n-j.bytesRead) / elapsed.Seconds())
			j.sampled = now
			j.bytesRead = n
		}
	}
	e.fill()
}

func (e *Engine) Close() error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil
	}
	e.closed = true
	close(e.stop)
	for j := range e.active {
		e.drop(j, "paused")
	}
	errs := e.client.Close()
	err := e.root.Close()
	e.mu.Unlock()
	<-e.done
	if err != nil || len(errs) != 0 {
		return errors.New("关闭下载引擎时出错")
	}
	return nil
}
