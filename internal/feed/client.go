// Package feed reads RSS subscriptions and retrieves torrent metadata.
package feed

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"autoanime/internal/model"
)

const (
	maxRSS     = 4 << 20
	maxTorrent = 4 << 20
	maxURL     = 8192
)

var (
	errURL      = errors.New("地址无效，请使用不含用户名和密码的 HTTP(S) 地址")
	errPrivate  = errors.New("禁止访问内网或本机地址；自建订阅源需显式启用 --allow-private-feeds")
	errRedirect = errors.New("重定向次数过多")
)

// Client shares the same network policy for RSS and untrusted enclosure URLs.
type Client struct {
	http         *http.Client
	allowPrivate bool
}

// New enables private destinations only for explicitly trusted deployments.
func New(allowPrivate bool) *Client {
	c := &Client{allowPrivate: allowPrivate}
	d := &net.Dialer{Timeout: 8 * time.Second}
	if !allowPrivate {
		d.ControlContext = checkDial
	}
	c.http = &http.Client{
		Timeout: 25 * time.Second,
		Transport: &http.Transport{
			// No environment proxies: the checked peer must be the destination.
			DialContext:            d.DialContext,
			TLSHandshakeTimeout:    8 * time.Second,
			IdleConnTimeout:        60 * time.Second,
			MaxIdleConns:           16,
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Even a same-origin redirect must not expose subscription tokens.
			req.Header.Del("Referer")
			if len(via) > 5 {
				return errRedirect
			}
			return c.checkURL(req.URL)
		},
	}
	return c
}

func (c *Client) checkURL(u *url.URL) error {
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		host == "" || strings.Contains(host, "%") || len(u.String()) > maxURL {
		return errURL
	}
	if c.allowPrivate {
		return nil
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return errPrivate
	}
	if ip, err := netip.ParseAddr(host); err == nil && !publicIP(ip) {
		return errPrivate
	}
	return nil
}

// IsGlobalUnicast includes special-use ranges. Also exclude IPv6 translation
// and transition mechanisms that can embed a non-public IPv4 destination.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

var publicV6 = netip.MustParsePrefix("2000::/3")

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || (ip.Is6() && !publicV6.Contains(ip)) {
		return false
	}
	for _, prefix := range reserved {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// ControlContext runs for every resolved candidate, immediately before connect.
// Do not validate a hostname and then re-resolve it (DNS rebinding).
func checkDial(_ context.Context, _, address string, _ syscall.RawConn) error {
	peer, err := netip.ParseAddrPort(address)
	if err != nil || !publicIP(peer.Addr()) {
		return errPrivate
	}
	// A NAS may have its own globally routable IPv6 address.
	local, err := net.InterfaceAddrs()
	if err != nil {
		return errPrivate
	}
	for _, a := range local {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(peer.Addr().AsSlice()) {
			return errPrivate
		}
	}
	return nil
}

// Never propagate url.Error, server-supplied status text, or malformed headers:
// they may contain private subscription URLs or tracker credentials.
func requestError(err error) error {
	for _, safe := range []error{errPrivate, errURL, errRedirect} {
		if errors.Is(err, safe) {
			return safe
		}
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("请求已取消：%w", context.Canceled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("请求超时：%w", context.DeadlineExceeded)
	}
	return errors.New("请求失败，请检查网络、地址及 HTTPS 证书")
}

// open applies the same destination and redirect policy to RSS, metadata and
// the streamed Mikan catalog. The caller owns the body on success.
func (c *Client) open(ctx context.Context, raw string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(raw), nil)
	if err != nil {
		return nil, errURL
	}
	if err := c.checkURL(req.URL); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "AutoAnime/1.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, requestError(err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("请求失败：HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func (c *Client) get(ctx context.Context, raw string, limit int64) ([]byte, *url.URL, error) {
	resp, err := c.open(ctx, raw)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	// Limit the decompressed stream even when Content-Length is absent.
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, nil, requestError(err)
	}
	if int64(len(data)) > limit {
		return nil, nil, fmt.Errorf("响应超过 %d MiB 上限", limit>>20)
	}
	if len(data) == 0 {
		return nil, nil, errors.New("服务器返回了空内容")
	}
	return data, resp.Request.URL, nil
}

// Fetch resolves relative links against the final URL after redirects.
func (c *Client) Fetch(ctx context.Context, raw string) ([]model.Item, error) {
	data, base, err := c.get(ctx, raw, maxRSS)
	if err != nil {
		return nil, err
	}
	return c.parse(data, base)
}

// Torrent retrieves opaque bytes. The engine validates the metainfo before use.
func (c *Client) Torrent(ctx context.Context, raw string) ([]byte, error) {
	data, _, err := c.get(ctx, raw, maxTorrent)
	return data, err
}
