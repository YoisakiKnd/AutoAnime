package feed

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"autoanime/internal/model"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".xml")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMikan(t *testing.T) {
	rss := fixture(t, "mikan")
	const metadata = "d4:infodee" // only test byte transport, no real torrent
	mux := http.NewServeMux()
	mux.HandleFunc("GET /sub", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/v2/RSS/Bangumi", http.StatusFound)
	})
	mux.HandleFunc("GET /v2/RSS/Bangumi", func(w http.ResponseWriter, r *http.Request) {
		if r.Referer() != "" {
			t.Error("redirect sent Referer")
		}
		w.Write(rss)
	})
	mux.HandleFunc("GET /v2/Download/abc.torrent", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "token=test&id=1" {
			t.Errorf("query %q", r.URL.RawQuery)
		}
		w.Write([]byte(metadata))
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	c := New(true)
	items, err := c.Fetch(t.Context(), s.URL+"/sub?token=private")
	if err != nil || len(items) != 2 {
		t.Fatalf("Fetch: %+v, %v", items, err)
	}
	first := items[0]
	if first.Title != "[字幕组] 星空散步 - 01 [1080p][CHS]" || first.GUID == "" ||
		first.URL != s.URL+"/v2/Download/abc.torrent?token=test&id=1" || items[1].Title != "广告 & 特典" {
		t.Fatalf("unexpected items: %+v", items)
	}
	b, err := c.Torrent(t.Context(), first.URL)
	if err != nil || string(b) != metadata {
		t.Fatalf("Torrent: %q, %v", b, err)
	}
}

func TestReleaseMetadata(t *testing.T) {
	data := `<rss><channel><item><title>星海</title><torrent xmlns="https://mikanani.me/0.1/"><pubDate>2026-04-23T21:04:00</pubDate><contentLength>1000</contentLength></torrent><enclosure url="a.torrent" type="image/jpeg" length="20"/><enclosure url="b.torrent" type="application/x-bittorrent" length="1024"/></item><item><title>星海2</title><pubDate>Thu, 23 Apr 2026 21:00:00 +0800</pubDate><enclosure url="c.torrent" length="?"/></item></channel></rss>`
	base, _ := url.Parse("https://example.org/feed")
	items, err := New(false).parse([]byte(data), base)
	if err != nil || len(items) != 2 || items[0].Size != 1024 || items[0].Published != "2026-04-23 21:04" || items[1].Size != 0 || items[1].Published != "2026-04-23 21:00" {
		t.Fatal(items, err)
	}
}

func TestACGRip(t *testing.T) {
	rss := fixture(t, "acgrip")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(rss) }))
	defer s.Close()
	items, err := New(true).Fetch(t.Context(), s.URL+"/.xml")
	if err != nil || len(items) != 3 {
		t.Fatalf("Fetch: %+v, %v", items, err)
	}
	want := model.Item{GUID: "acg-12", Title: "[Group] 海边小镇 & 灯塔 - 02", URL: s.URL + "/t/12.torrent", Size: 1024}
	if items[0] != want || items[1].URL != "http://cdn.example/dl?id=13" || items[2].URL != s.URL+"/t/14.TORRENT?download=1" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestStableGUID(t *testing.T) {
	base, _ := url.Parse("https://feed.example/rss?token=private")
	parse := func(title, query string) model.Item {
		t.Helper()
		xml := `<rss><channel><item><title>` + title + `</title><enclosure url="/get?` + query + `"/></item></channel></rss>`
		items, err := New(false).parse([]byte(xml), base)
		if err != nil || len(items) != 1 {
			t.Fatalf("parse: %+v, %v", items, err)
		}
		return items[0]
	}
	a := parse("第 1 集", "token=secret&amp;id=1&amp;fmt=bt")
	b := parse("E01", "fmt=bt&amp;id=1&amp;token=other")
	c := parse("E01", "fmt=bt&amp;id=2&amp;token=other")
	if a.GUID == "" || strings.Contains(a.GUID, "secret") || a.GUID != b.GUID || a.GUID == c.GUID {
		t.Fatalf("unexpected IDs: %q %q %q", a.GUID, b.GUID, c.GUID)
	}
	if parse("E01", "token=first").GUID == parse("E02", "token=second").GUID {
		t.Fatal("lost distinct token-only downloads")
	}
}

func TestSkipInvalidItems(t *testing.T) {
	base, _ := url.Parse("https://feed.example/RSS")
	rss := `<rss xmlns="urn:rss"><channel>
 <item><title>bad URL</title><enclosure url="/%zz"/></item>
 <item><title>poster</title><enclosure type="image/png" url="/a.png"/></item>
 <item><title>private</title><enclosure url="http://[::1]/test.torrent"/></item>
 <item><title>file</title><link>file:///tmp/file.torrent</link></item>
 <item><title>magnet</title><enclosure url="magnet:?xt=test"/></item>
 <item><title>empty</title><enclosure url=""/></item>
 <item><title>  </title><enclosure url="/a.torrent"/></item>
 <item><title>good</title><enclosure type="application/x-bittorrent" url="http://localhost/blocked"/><enclosure url="/good.torrent"/></item>
 </channel></rss>`
	items, err := New(false).parse([]byte("\uFEFF"+rss), base)
	if err != nil || len(items) != 1 || items[0].URL != "https://feed.example/good.torrent" {
		t.Fatalf("parse: %+v, %v", items, err)
	}
}

func TestInvalidRSS(t *testing.T) {
	base, _ := url.Parse("https://feed.example/rss")
	c := New(false)
	const empty = "<rss><channel/></rss>"
	for _, data := range []string{
		"", "<html/>", "<rss/>", "<rss><channel>", "<rss><channel><item></rss>",
		empty + "trailing", empty + empty, "<rss><channel/><channel/></rss>",
		"<rss><channel>" + strings.Repeat("<item/>", 4097) + "</channel></rss>",
	} {
		if items, err := c.parse([]byte(data), base); err == nil || items != nil {
			t.Errorf("accepted malformed RSS (length %d)", len(data))
		}
	}
	if items, err := c.parse([]byte(empty), base); err != nil || items == nil || len(items) != 0 {
		t.Fatalf("empty channel: %+v, %v", items, err)
	}
}

func TestMatch(t *testing.T) {
	const title = "[Group] 星空散步 - 01 [1080P][CHS]"
	for _, tc := range []struct {
		include, exclude string
		want, invalid    bool
	}{
		{"", "", true, false},
		{`^\[group\].*星空.*\d+p`, "720p|cht", true, false},
		{"星空", `\[chs\]`, false, false},
		{"", "group", false, false},
		{"720p", "", false, false},
		{"(secret", "", false, true},
		{"not-in-title", "[secret", false, true},
	} {
		ok, err := Match(model.Subscription{Include: tc.include, Exclude: tc.exclude}, title)
		if ok != tc.want || (err != nil) != tc.invalid || (err != nil && strings.Contains(err.Error(), "secret")) {
			t.Errorf("Match(%q,%q) = %v,%v", tc.include, tc.exclude, ok, err)
		}
	}
}
