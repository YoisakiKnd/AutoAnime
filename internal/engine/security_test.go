package engine

import (
	"bytes"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"

	"github.com/anacrolix/torrent/metainfo"
)

func TestInvalidMetadata(t *testing.T) {
	valid, _ := single(t, "sample")
	for _, data := range [][]byte{
		nil, []byte("de"), append(valid, 'e'), make([]byte, maxMetadata+1),
		[]byte("d4:infode4:infodee"), []byte("d4:info99999999:xe"),
		[]byte("d4:infol" + strings.Repeat("de", 20000) + "ee"),
		[]byte("d4:info" + strings.Repeat("l", 32) + strings.Repeat("e", 33)),
	} {
		if _, err := Inspect(data); err == nil {
			t.Errorf("accepted invalid %d byte torrent", len(data))
		}
	}
	baseline := metainfo.Info{Name: "sample", Length: 1, PieceLength: 16384, Pieces: make([]byte, 20)}
	reject := func(info metainfo.Info) {
		t.Helper()
		if _, err := Inspect(encode(t, metainfo.MetaInfo{InfoBytes: encode(t, info)})); err == nil {
			t.Errorf("accepted invalid info: %+v", info)
		}
	}
	for _, name := range []string{"", ".", "..", "../bad", "/etc/hosts", "bad/name", "..\\bad", "C:evil", "a\x00b", "bad\xff"} {
		info := baseline
		info.Name = name
		reject(info)
	}
	for _, change := range []func(*metainfo.Info){
		func(i *metainfo.Info) { i.NameUtf8 = "../bad" },
		func(i *metainfo.Info) { i.Attr = "l" },
		func(i *metainfo.Info) { i.Length = -1 },
		func(i *metainfo.Info) { i.Length = 1 << 62 },
		func(i *metainfo.Info) { i.PieceLength = 0 },
		func(i *metainfo.Info) { i.PieceLength = 1 << 31 },
		func(i *metainfo.Info) { i.MetaVersion = 2 },
		func(i *metainfo.Info) { i.Pieces = make([]byte, 19) },
		func(i *metainfo.Info) { i.Files = []metainfo.FileInfo{{Path: []string{"a"}, Length: 1}} },
	} {
		info := baseline
		change(&info)
		reject(info)
	}
	for _, files := range [][]metainfo.FileInfo{
		{{Length: 1}},
		{{Length: 1, Path: []string{"..", "a"}}},
		{{Length: 1, Path: []string{"a"}, PathUtf8: []string{"../bad"}}},
		{{Length: 1, Path: []string{"a"}, ExtendedFileAttrs: metainfo.ExtendedFileAttrs{Attr: "hl"}}},
		{{Length: 1, Path: []string{"a"}, ExtendedFileAttrs: metainfo.ExtendedFileAttrs{SymlinkPath: []string{"b"}}}},
		{{Length: 1, Path: []string{"a"}}, {Length: 1, Path: []string{"A"}}},
		{{Length: 1, Path: []string{"a"}}, {Length: 1, Path: []string{"a", "b"}}},
	} {
		info := baseline
		info.Length = 0
		info.Files = files
		reject(info)
	}
}

func TestNetworkPolicy(t *testing.T) {
	public := networkPolicy{}
	cfg := public.config()
	if !cfg.NoDefaultPortForwarding || cfg.Seed || !cfg.DisableWebseeds || !cfg.DisableWebtorrent {
		t.Fatal("unsafe client config")
	}
	for _, s := range []string{"0.0.0.0", "127.0.0.1", "10.1.2.3", "100.64.0.1", "192.168.1.1", "169.254.169.254", "224.0.0.1", "::1", "::ffff:172.16.0.1", "64:ff9b::7f00:1", "fc00::1", "fe80::1", "2002:7f00:1::"} {
		if _, blocked := cfg.IPBlocklist.Lookup(net.ParseIP(s)); !blocked {
			t.Errorf("accepted %s", s)
		}
	}
	if !public.allows(netip.MustParseAddr("8.8.8.8")) || !public.allows(netip.MustParseAddr("2606:4700:4700::1111")) {
		t.Fatal("global addresses blocked")
	}
	// Verify the final socket checks independently of URL filtering.
	if conn, err := cfg.TrackerDialContext(t.Context(), "tcp", "127.0.0.1:1"); !errors.Is(err, errBlocked) {
		if conn != nil {
			conn.Close()
		}
		t.Fatalf("unexpected tracker dial result %v", err)
	}
	pc, err := cfg.TrackerListenPacket("udp4", "127.0.0.1:0")
	check(t, err)
	defer pc.Close()
	if _, err := pc.WriteTo([]byte("x"), pc.LocalAddr()); !errors.Is(err, errBlocked) {
		t.Fatalf("unexpected tracker write result %v", err)
	}
	data, _ := single(t, "safe")
	mi, err := metainfo.Load(bytes.NewReader(data))
	check(t, err)
	mi.Announce = "http://127.0.0.1:1/announce"
	mi.AnnounceList = metainfo.AnnounceList{{"udp://[::1]:80", "http://localhost", "http://user@tracker.example.org", "wss://tracker.example.org", "https://tracker.example.org/announce", "udp://tracker.example.org:8000"}}
	mi.UrlList = metainfo.UrlList{"http://127.0.0.1:1/seed"}
	mi.Nodes = []metainfo.Node{"127.0.0.1:1"}
	spec, _, err := inspect(encode(t, mi), public)
	check(t, err)
	if len(spec.Trackers) != 2 || len(spec.Webseeds)+len(spec.DhtNodes)+len(spec.Sources)+len(spec.PeerAddrs) != 0 {
		t.Fatalf("unfiltered torrent spec: %+v", spec)
	}
	loop := networkPolicy{loopback: true}
	spec, _, err = inspect(encode(t, mi), loop)
	check(t, err)
	if len(spec.Trackers) != 1 || spec.Trackers[0][0] != mi.Announce {
		t.Fatal("test engine accepted non-loopback tracker")
	}
}

func FuzzInspect(f *testing.F) {
	f.Add([]byte("d4:infod6:lengthi1e4:name1:x12:piece lengthi1e6:pieces20:12345678901234567890ee"))
	f.Fuzz(func(t *testing.T, data []byte) {
		h, err := Inspect(data)
		if err == nil && len(h) != 40 {
			t.Fatalf("bad hash length: %q", h)
		}
	})
}
