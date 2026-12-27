package engine

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/anacrolix/torrent/metainfo"
)

func TestLibraryCopyConflictAndIsolation(t *testing.T) {
	root, dest := t.TempDir(), t.TempDir()
	e := engineFor(t, root)
	out, err := e.libraryRoot(dest)
	check(t, err)
	defer out.Close()
	check(t, os.Mkdir(filepath.Join(root, "job"), 0755))
	src := filepath.Join(root, "job", "source.mkv")
	dst := filepath.Join(dest, "show.mkv")
	body := bytes.Repeat([]byte("fixture"), 50000)
	check(t, os.WriteFile(src, body, 0600))
	video := mediaFile{parts: []string{"source.mkv"}, size: int64(len(body))}
	copyFile := func(ctx context.Context) error { return e.exportFile(ctx, "job", video, out, "show.mkv") }
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if copyFile(ctx) == nil {
		t.Fatal("canceled copy succeeded")
	}
	if entries, err := os.ReadDir(dest); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	check(t, copyFile(t.Context()))
	check(t, copyFile(t.Context()))
	before, err := os.Stat(src)
	check(t, err)
	after, err := os.Stat(dst)
	check(t, err)
	if os.SameFile(before, after) {
		t.Fatal("source was hard-linked")
	}
	other := bytes.Repeat([]byte("changed"), 50000)
	check(t, os.WriteFile(dst, other, 0600))
	if err := copyFile(t.Context()); !errors.Is(err, errConflict) {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(dst)
	check(t, err)
	if !bytes.Equal(other, actual) {
		t.Fatal("conflict overwritten")
	}
	check(t, os.Remove(dst))
	if err := os.Symlink(src, dst); err == nil {
		if err := copyFile(t.Context()); !errors.Is(err, errConflict) {
			t.Fatal("destination symlink accepted", err)
		}
		check(t, os.Remove(dst))
	}
	check(t, os.Link(src, dst))
	if err := copyFile(t.Context()); !errors.Is(err, errLibrary) {
		t.Fatal("source with external links accepted", err)
	}
}

func TestLibrarySidecarsAndPacks(t *testing.T) {
	info := metainfo.Info{Name: "release"}
	for _, name := range []string{"clip.MKV", "clip.chs.ass", "clip.cht.srt", "clip.en.vtt", "other.srt", "readme.txt"} {
		info.Files = append(info.Files, metainfo.FileInfo{Path: []string{name}, Length: 10})
	}
	media, err := mediaFiles(&info)
	check(t, err)
	if len(media) != 4 || media[0].ext != ".mkv" || media[1].ext != ".zh-Hans.ass" || media[2].ext != ".zh-Hant.srt" || media[3].ext != ".en.vtt" {
		t.Fatal(media)
	}
	info.Files = append(info.Files, metainfo.FileInfo{Path: []string{"second.mp4"}, Length: 5})
	if _, err = mediaFiles(&info); err == nil {
		t.Fatal("ambiguous pack accepted")
	}
}
