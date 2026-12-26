package feed

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type mikanTransport func(*http.Request) (*http.Response, error)

func (f mikanTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMikanCatalog(t *testing.T) {
	const query = "星海 + 夏&冬?"
	c := New(false)
	c.http.Transport = mikanTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "mikanani.me" || r.Method != "GET" {
			t.Fatal(r.URL)
		}
		var body string
		switch r.URL.Path {
		case "/Home/Search":
			if r.URL.Query().Get("searchstr") != query || len(r.URL.Query()) != 1 {
				t.Fatal(r.URL)
			}
			body = `<ul class="an-ul">
<a href="/Home/Bangumi/32"><span class="an-text" title="星海 &amp; 夏">星海…</span></a>
<a href="/Home/Bangumi/32">重复</a><a href="https://other.invalid/Home/Bangumi/99">无关</a>
<a href="/Home/Bangumi/42"><span>星海</span> 第二季</a><a href="/Home/Bangumi/3x">坏编号</a>
</ul><div class="episode-table"><a href="/Home/Bangumi/43">忽略</a>` + strings.Repeat("x", 1<<20)
		case "/Home/Bangumi/42":
			body = `<p class="bangumi-title">星海 第二季</p>
<a data-anchor="#66" class="subgroup-name subgroup-66">  青空 <b>字幕组</b>  </a>
<a class="subgroup-name" data-anchor="#66">重复</a>
<a data-anchor="#67">其他链接</a><a data-anchor="#-9" class="subgroup-name">负数</a>`
		default:
			t.Fatalf("unexpected request %v", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	result, err := c.SearchMikan(t.Context(), "  "+query+" ")
	if err != nil || len(result.Shows) != 2 || result.Shows[0].Name != "星海 & 夏" || result.Shows[1].Name != "星海 第二季" || result.Shows[1].ID != 42 || result.Shows[1].URL != "https://mikanani.me/RSS/Bangumi?bangumiId=42" {
		t.Fatal(result, err)
	}
	if !strings.HasPrefix(result.KeywordURL, "https://mikanani.me/RSS/Search?searchstr=") || !strings.Contains(result.KeywordURL, "+%2B+") || !strings.Contains(result.KeywordURL, "%26") {
		t.Fatal(result.KeywordURL)
	}
	groups, err := c.MikanGroups(t.Context(), 42)
	if err != nil || len(groups) != 1 || groups[0].Name != "青空 字幕组" || groups[0].URL != "https://mikanani.me/RSS/Bangumi?bangumiId=42&subgroupid=66" {
		t.Fatal(groups, err)
	}
}

func TestMikanCatalogBounds(t *testing.T) {
	c := New(false)
	c.http.Transport = mikanTransport(func(*http.Request) (*http.Response, error) { t.Fatal("invalid request dialed"); return nil, nil })
	for _, q := range []string{" ", strings.Repeat("星", 81)} {
		if _, err := c.SearchMikan(t.Context(), q); !errors.Is(err, ErrMikanQuery) {
			t.Fatal(err)
		}
	}
	if _, err := c.MikanGroups(t.Context(), 0); err == nil {
		t.Fatal("invalid show")
	}
	for _, body := range []string{`<div class="no-subscribe-bangumi hidden">none</div>`, `<div class="episode-table">`} {
		list, err := parseMikan(strings.NewReader(body), 0)
		if err != nil || list == nil || len(list) > 0 {
			t.Fatal(list, err)
		}
	}
	for _, body := range []string{"<html>unexpected</html>", strings.Repeat(" ", 520<<10) + `<a href="/Home/Bangumi/45">too late</a>`} {
		if _, err := parseMikan(strings.NewReader(body), 0); err == nil {
			t.Fatal("unrecognized catalog treated as success")
		}
	}
}
