package feed

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"autoanime/internal/model"
)

var errRSS = errors.New("无法解析 RSS，请检查订阅地址及 XML 格式")

// Match uses case-insensitive Go regular expressions. Validate both filters
// even if the title fails the first one (including during subscription setup).
func Match(sub model.Subscription, title string) (bool, error) {
	filter, err := CompileFilter(sub)
	return err == nil && filter(title), err
}

func CompileFilter(sub model.Subscription) (func(string) bool, error) {
	var include, exclude *regexp.Regexp
	if sub.Include != "" {
		re, err := regexp.Compile("(?i)" + sub.Include)
		if err != nil {
			return nil, errors.New("包含正则表达式无效")
		}
		include = re
	}
	if sub.Exclude != "" {
		re, err := regexp.Compile("(?i)" + sub.Exclude)
		if err != nil {
			return nil, errors.New("排除正则表达式无效")
		}
		exclude = re
	}
	return func(title string) bool {
		return (include == nil || include.MatchString(title)) && (exclude == nil || !exclude.MatchString(title))
	}, nil
}

// Match local XML names, so prefixed elements and the torrent extension
// used alongside ordinary RSS elements need no namespace-specific handling.
type rssItem struct {
	Title   string   `xml:"title"`
	GUID    string   `xml:"guid"`
	Links   []string `xml:"link"`
	PubDate string   `xml:"pubDate"`
	Torrent struct {
		Length  string `xml:"contentLength"`
		PubDate string `xml:"pubDate"`
	} `xml:"torrent"`
	Enclosures []struct {
		Length string `xml:"length,attr"`
		URL    string `xml:"url,attr"`
		Type   string `xml:"type,attr"`
	} `xml:"enclosure"`
}

func (c *Client) releaseMetadata(entry rssItem, base, chosen *url.URL) (int64, string) {
	length := entry.Torrent.Length
	for _, enc := range entry.Enclosures {
		if enc.Length != "" {
			if u := c.resolve(base, enc.URL); u != nil && u.String() == chosen.String() {
				length = enc.Length
				break
			}
		}
	}
	size, err := strconv.ParseInt(strings.TrimSpace(length), 10, 64)
	if err != nil || size < 0 || size > 1<<40 {
		size = 0
	}
	for _, raw := range []string{entry.Torrent.PubDate, entry.PubDate} {
		if raw == "" || len(raw) > 80 {
			continue
		}
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", time.RFC1123Z, time.RFC1123} {
			if date, err := time.Parse(layout, strings.TrimSpace(raw)); err == nil {
				return size, date.Format("2006-01-02 15:04")
			}
		}
	}
	return size, ""
}

func (c *Client) resolve(base *url.URL, raw string) *url.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") || len(raw) > maxURL {
		return nil
	}
	u, err := base.Parse(raw)
	if err != nil || c.checkURL(u) != nil {
		return nil
	}
	u.Fragment, u.RawFragment = "", ""
	return u
}

func (c *Client) downloadURL(base *url.URL, item rssItem) *url.URL {
	var torrent, fallback *url.URL
	for _, enc := range item.Enclosures {
		u := c.resolve(base, enc.URL)
		if u == nil {
			continue
		}
		typ, _, _ := strings.Cut(enc.Type, ";")
		switch strings.ToLower(strings.TrimSpace(typ)) {
		case "application/x-bittorrent":
			return u
		case "", "application/octet-stream":
			if fallback == nil {
				fallback = u
			}
		}
		if torrent == nil && strings.HasSuffix(strings.ToLower(u.Path), ".torrent") {
			torrent = u
		}
	}
	if torrent != nil {
		return torrent
	}
	// A normal Mikan or ACG.RIP link points to HTML, not metainfo.
	for _, link := range item.Links {
		if u := c.resolve(base, link); u != nil && strings.HasSuffix(strings.ToLower(u.Path), ".torrent") {
			return u
		}
	}
	return fallback
}

// Keep provider GUIDs opaque. Without one, derive an identity independent of
// title edits, query order and rotating credentials. Don't rewrite the actual URL.
func downloadID(u url.URL) string {
	u.Host = strings.ToLower(u.Host)
	q, err := url.ParseQuery(u.RawQuery)
	if err == nil {
		for key := range q {
			switch strings.ToLower(key) {
			case "token", "access_token", "passkey", "signature", "expires":
				q.Del(key)
			}
		}
		// A generic /get?token=... endpoint may encode the entire file ID
		// in the token. Don't collapse unrelated episodes in that case.
		if len(q) != 0 || strings.HasSuffix(strings.ToLower(u.Path), ".torrent") {
			u.RawQuery = q.Encode()
		}
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(u.String())))
}

func (c *Client) parse(data []byte, base *url.URL) ([]model.Item, error) {
	dec := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\uFEFF"))))
	items := make([]model.Item, 0)
	seenGUID := make(map[string]bool)
	seenURL := make(map[string]bool)
	// Only descend through rss > channel. Decode one item at a time and skip
	// unrelated subtrees so a feed full of empty items can't inflate into a big slice.
	var root, channel bool
	var depth, count int
	for {
		token, err := dec.Token()
		if err == io.EOF && channel {
			return items, nil
		}
		if err != nil {
			return nil, errRSS
		}
		switch e := token.(type) {
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(e)) != 0 {
				return nil, errRSS
			}
		case xml.EndElement:
			depth--
		case xml.StartElement:
			switch {
			case depth == 0:
				if root || e.Name.Local != "rss" {
					return nil, errRSS
				}
				root = true
				depth++
			case depth == 1 && e.Name.Local == "channel":
				if channel {
					return nil, errRSS
				}
				channel = true
				depth++
			case depth == 2 && e.Name.Local == "item":
				count++
				if count > 4096 {
					return nil, errors.New("RSS 条目超过 4096 条上限")
				}
				var entry rssItem
				if dec.DecodeElement(&entry, &e) != nil {
					return nil, errRSS
				}
				title := strings.TrimSpace(entry.Title)
				u := c.downloadURL(base, entry)
				if u == nil || title == "" {
					continue
				}
				key := downloadID(*u)
				guid := strings.TrimSpace(entry.GUID)
				if guid == "" {
					guid = key
				}
				if seenGUID[guid] || seenURL[key] {
					continue
				}
				seenGUID[guid], seenURL[key] = true, true
				size, published := c.releaseMetadata(entry, base, u)
				items = append(items, model.Item{GUID: guid, Title: title, URL: u.String(), Size: size, Published: published})
			default:
				if dec.Skip() != nil {
					return nil, errRSS
				}
			}
		}
	}
}
