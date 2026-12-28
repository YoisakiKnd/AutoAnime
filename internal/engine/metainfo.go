package engine

import (
	"bytes"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"autoanime/internal/model"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

const (
	maxMetadata = 4 << 20
	maxFiles    = 256 // File descriptors are pinned for the duration of the transfer.
	maxSize     = 1 << 40
	maxPieces   = 1 << 17
)

var (
	errMetadata = errors.New("种子元信息无效或超出限制，仅支持 v1 种子")
	errPath     = errors.New("种子包含不安全或冲突的文件路径")
)

// Inspect validates the same bytes used by Add, without opening any files or sockets.
func Inspect(data []byte) (string, error) {
	spec, _, err := inspect(data, networkPolicy{})
	if err != nil {
		return "", err
	}
	return spec.InfoHash.HexString(), nil
}

// Files validates metadata without starting a torrent or touching disk.
func Files(data []byte) ([]model.TorrentFile, error) {
	spec, _, err := inspect(data, networkPolicy{})
	if err != nil {
		return nil, err
	}
	var info metainfo.Info
	if bencode.Unmarshal(spec.InfoBytes, &info) != nil {
		return nil, errMetadata
	}
	var files []model.TorrentFile
	for f := range info.UpvertedV1Files() {
		files = append(files, model.TorrentFile{Name: strings.Join(f.PathComponents(&info), "/"), Size: f.Length})
	}
	return files, nil
}

func inspect(data []byte, policy networkPolicy) (*torrent.TorrentSpec, int64, error) {
	if len(data) == 0 || len(data) > maxMetadata || data[0] != 'd' {
		return nil, 0, errMetadata
	}
	scan := scanner{data: data, budget: 16384}
	if !scan.value(0) || len(scan.data) != 0 {
		return nil, 0, errMetadata
	}
	// Allowlist outer fields. In particular never pass web seeds, bootstrap nodes,
	// alternative sources or arbitrary peer addresses from the feed to the client.
	var meta struct {
		Info     bencode.Bytes         `bencode:"info"`
		Announce string                `bencode:"announce"`
		Trackers metainfo.AnnounceList `bencode:"announce-list"`
	}
	if bencode.Unmarshal(data, &meta) != nil || len(meta.Info) == 0 || meta.Info[0] != 'd' {
		return nil, 0, errMetadata
	}
	var info metainfo.Info
	if bencode.Unmarshal(meta.Info, &info) != nil {
		return nil, 0, errMetadata
	}
	size, err := validate(&info)
	if err != nil {
		return nil, 0, err
	}
	spec := &torrent.TorrentSpec{
		AddTorrentOpts: torrent.AddTorrentOpts{InfoHash: metainfo.HashBytes(meta.Info), InfoBytes: meta.Info},
		Trackers:       policy.trackers(append(meta.Trackers, []string{meta.Announce})),
	}
	return spec, size, nil
}

// Bound decoder work before allocating typed slices. A small bencoded list
// can expand into millions of FileInfo values. Reject ambiguous dictionaries
// and v2 file trees before their recursive custom decoders run.
type scanner struct {
	data   []byte
	budget int
}

func (s *scanner) str() ([]byte, bool) {
	i := bytes.IndexByte(s.data, ':')
	if i < 1 || i > 8 || s.data[0] < '0' || s.data[0] > '9' {
		return nil, false
	}
	n, err := strconv.Atoi(string(s.data[:i]))
	if err != nil || n > len(s.data)-i-1 {
		return nil, false
	}
	val := s.data[i+1 : i+1+n]
	s.data = s.data[i+1+n:]
	return val, true
}

func (s *scanner) value(depth int) bool {
	s.budget--
	if depth > 12 || s.budget < 0 || len(s.data) == 0 {
		return false
	}
	typ := s.data[0]
	switch typ {
	case 'i':
		end := bytes.IndexByte(s.data, 'e')
		if end < 2 || end > 21 {
			return false
		}
		s.data = s.data[end+1:]
		return true // The bencode decoder validates the digits.
	case 'd', 'l':
		s.data = s.data[1:]
		keys := make(map[string]bool)
		for len(s.data) > 0 && s.data[0] != 'e' {
			if typ == 'd' {
				b, ok := s.str()
				if !ok || len(b) > 256 {
					return false
				}
				key := string(b)
				if keys[key] || key == "file tree" || key == "symlink path" {
					return false
				}
				keys[key] = true
			}
			if !s.value(depth + 1) {
				return false
			}
		}
		if len(s.data) == 0 || keys["files"] && keys["length"] {
			return false
		}
		s.data = s.data[1:]
		return true
	default:
		_, ok := s.str()
		return ok
	}
}

func validate(info *metainfo.Info) (int64, error) {
	if info.MetaVersion != 0 || info.PieceLength <= 0 || info.PieceLength > 64<<20 || len(info.Files) > maxFiles || len(info.Pieces) > maxPieces*20 {
		return 0, errMetadata
	}
	if !safeName(info.Name) || info.NameUtf8 != "" && !safeName(info.NameUtf8) || strings.Contains(info.Attr, "l") {
		return 0, errPath
	}
	claims := make(map[string]bool)
	var total int64
	for file := range info.UpvertedV1Files() {
		if file.Length < 0 || file.Length > maxSize-total {
			return 0, errMetadata
		}
		total += file.Length
		if strings.Contains(file.Attr, "l") || info.IsDir() && !safePath(file.Path) || len(file.PathUtf8) > 0 && !safePath(file.PathUtf8) {
			return 0, errPath
		}
		// Do not permit two files to share a name, or one to be a directory of another.
		parts := file.PathComponents(info)
		var path string
		for i, part := range parts {
			path = filepath.Join(path, strings.ToLower(part))
			dir := i < len(parts)-1
			if wasDir, exists := claims[path]; exists && !(dir && wasDir) {
				return 0, errPath
			}
			claims[path] = dir
		}
	}
	if total == 0 || (total+info.PieceLength-1)/info.PieceLength*20 != int64(len(info.Pieces)) {
		return 0, errMetadata
	}
	return total, nil
}

func safePath(path []string) bool {
	if len(path) == 0 || len(path) > 16 {
		return false
	}
	for _, part := range path {
		if !safeName(part) {
			return false
		}
	}
	return true
}

func safeName(s string) bool {
	return s != "" && s != "." && s != ".." && len(s) <= 255 && utf8.ValidString(s) && filepath.IsLocal(s) &&
		!strings.ContainsAny(s, "/\\:") && strings.IndexFunc(s, unicode.IsControl) < 0 && strings.TrimSpace(s) != ""
}
