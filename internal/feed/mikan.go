package feed

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"autoanime/internal/model"
	"golang.org/x/net/html"
)

const mikanOrigin = "https://mikanani.me"

var ErrMikanQuery = errors.New("请输入 1 到 80 个字符的蜜柑搜索词")

func (c *Client) SearchMikan(ctx context.Context, query string) (model.MikanSearch, error) {
	query = strings.TrimSpace(query)
	if query == "" || !utf8.ValidString(query) || utf8.RuneCountInString(query) > 80 {
		return model.MikanSearch{}, ErrMikanQuery
	}
	path := "/Search?searchstr=" + url.QueryEscape(query)
	shows, err := c.mikanPage(ctx, "/Home"+path, 0)
	if err != nil {
		return model.MikanSearch{}, err
	}
	return model.MikanSearch{KeywordURL: mikanOrigin + "/RSS" + path, Shows: shows}, nil
}

func (c *Client) MikanGroups(ctx context.Context, showID int64) ([]model.MikanOption, error) {
	if showID <= 0 {
		return nil, errors.New("无效的蜜柑番剧编号")
	}
	return c.mikanPage(ctx, fmt.Sprintf("/Home/Bangumi/%d", showID), showID)
}

func (c *Client) mikanPage(ctx context.Context, path string, showID int64) ([]model.MikanOption, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := c.open(ctx, mikanOrigin+path)
	if err != nil {
		return nil, fmt.Errorf("蜜柑计划：%w", err)
	}
	defer resp.Body.Close()
	return parseMikan(resp.Body, showID)
}

func attr(t html.Token, name string) string {
	for _, a := range t.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func mikanAnchorID(tok html.Token, group bool) int64 {
	var raw string
	if group {
		if !slices.Contains(strings.Fields(attr(tok, "class")), "subgroup-name") {
			return 0
		}
		raw, _ = strings.CutPrefix(attr(tok, "data-anchor"), "#")
	} else {
		u, err := url.Parse(attr(tok, "href"))
		if err != nil || u.User != nil || (u.Host != "" && u.Host != "mikanani.me") || (u.Scheme != "" && u.Scheme != "https") {
			return 0
		}
		var ok bool
		raw, ok = strings.CutPrefix(u.Path, "/Home/Bangumi/")
		if !ok {
			return 0
		}
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// Search cards and the group sidebar precede the (often multi-MiB) episode
// table. Read only that prefix; never follow scraped links or use them as RSS.
func parseMikan(r io.Reader, showID int64) ([]model.MikanOption, error) {
	return parseCatalog(r, showID, false)
}

func parseCatalog(r io.Reader, showID int64, calendar bool) ([]model.MikanOption, error) {
	z := html.NewTokenizer(io.LimitReader(r, 512<<10))
	out := make([]model.MikanOption, 0)
	seen := make(map[int64]bool)
	var active int64
	var title string
	var cover string
	day, limit := -1, 100
	if calendar {
		limit = 256
	}
	var text strings.Builder
	recognized := false
scan:
	for {
		switch z.Next() {
		case html.ErrorToken:
			if z.Err() != io.EOF {
				return nil, requestError(z.Err())
			}
			break scan
		case html.StartTagToken:
			tok := z.Token()
			classes := strings.Fields(attr(tok, "class"))
			if calendar && slices.Contains(classes, "sk-bangumi") {
				d, err := strconv.Atoi(attr(tok, "data-dayofweek"))
				day = -1
				if err == nil && d >= 0 && d <= 8 {
					day = d
				}
			}
			if calendar && day < 0 {
				continue
			}
			if tok.Data == "li" {
				cover = ""
			}
			if src := attr(tok, "data-src"); src != "" && showID == 0 {
				cover = coverKey(src)
			}
			if slices.Contains(classes, "episode-table") {
				recognized = true
				break scan
			}
			if showID == 0 && slices.Contains(classes, "no-subscribe-bangumi") {
				return out, nil
			}
			if showID != 0 && slices.Contains(classes, "bangumi-title") {
				recognized = true
			}
			if active != 0 && slices.Contains(classes, "an-text") {
				title = attr(tok, "title")
			}
			if tok.Data != "a" {
				continue
			}
			active, title = mikanAnchorID(tok, showID != 0), ""
			if calendar {
				title = attr(tok, "title")
			}
			text.Reset()
			if seen[active] {
				active = 0
			}
		case html.TextToken:
			if active != 0 {
				text.Write(z.Text())
			}
		case html.EndTagToken:
			if active == 0 {
				continue
			}
			tag, _ := z.TagName()
			if string(tag) != "a" {
				continue
			}
			id := active
			active = 0
			if title == "" {
				title = text.String()
			}
			name := strings.Join(strings.Fields(title), " ")
			if name == "" || len(name) > 256 {
				continue
			}
			seen[id] = true
			rss := fmt.Sprintf("%s/RSS/Bangumi?bangumiId=%d", mikanOrigin, id)
			if showID != 0 {
				rss = fmt.Sprintf("%s/RSS/Bangumi?bangumiId=%d&subgroupid=%d", mikanOrigin, showID, id)
			}
			entry := model.MikanOption{ID: id, Name: name, URL: rss, Cover: cover}
			if calendar {
				entry.Day = day
			}
			out = append(out, entry)
			if len(out) == limit {
				break scan
			}
		}
	}
	if !recognized && len(out) == 0 {
		return nil, errors.New("未识别蜜柑页面，请稍后重试或手动填写 RSS 地址")
	}
	return out, nil
}
