package engine

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/iplist"
	"github.com/anacrolix/torrent/metainfo"
)

// Apply the same address policy to trackers, peers returned by trackers,
// PEX and DHT. Test clients cannot contact public or LAN peers.
type networkPolicy struct {
	loopback bool
	local    map[netip.Addr]bool
}

func newPolicy(loopback bool) networkPolicy {
	policy := networkPolicy{loopback: loopback}
	if loopback {
		return policy
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return policy
	}
	policy.local = make(map[netip.Addr]bool)
	for _, addr := range addrs {
		if prefix, err := netip.ParsePrefix(addr.String()); err == nil {
			policy.local[prefix.Addr().Unmap()] = true
		}
	}
	return policy
}

func (p networkPolicy) config() *torrent.ClientConfig {
	cfg := torrent.NewDefaultClientConfig()
	cfg.ListenPort = 0
	cfg.NoDefaultPortForwarding = true
	cfg.Seed = false
	cfg.DisableAggressiveUpload = true
	cfg.DisableWebtorrent = true
	cfg.DisableWebseeds = true
	cfg.DisableAcceptRateLimiting = false
	cfg.IPBlocklist = p
	cfg.TrackerDialContext = p.dial
	cfg.TrackerListenPacket = p.listenPacket
	// Do not send private tracker URLs/passkeys to the server log.
	cfg.Slogger = slog.New(slog.DiscardHandler)
	if p.loopback {
		cfg.ListenHost = func(string) string { return "127.0.0.1" }
		cfg.DisableIPv6 = true
		cfg.DisablePEX = true
		cfg.DisableUTP = true
		cfg.NoDHT = true
	}
	return cfg
}

var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func (p networkPolicy) allows(ip netip.Addr) bool {
	ip = ip.Unmap()
	if p.loopback {
		return ip == netip.MustParseAddr("127.0.0.1")
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || p.local[ip] {
		return false
	}
	// Only IPv6 global unicast (2000::/3), not e.g. IPv4-compatible or NAT64.
	if ip.Is6() && ip.As16()[0]&0xe0 != 0x20 {
		return false
	}
	for _, prefix := range special {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func (p networkPolicy) NumRanges() int { return len(special) + len(p.local) }
func (p networkPolicy) Lookup(ip net.IP) (iplist.Range, bool) {
	addr, _ := netip.AddrFromSlice(ip)
	return iplist.Range{Description: "non-public endpoint"}, !p.allows(addr)
}

func (p networkPolicy) trackers(list metainfo.AnnounceList) [][]string {
	var ret [][]string
	seen := map[string]bool{}
	for _, raw := range list.DistinctValues() {
		if len(raw) > 2048 {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.User != nil || u.Hostname() == "" || u.Fragment != "" {
			continue
		}
		if u.Scheme != "http" && u.Scheme != "https" && !(u.Scheme == "udp" && u.Port() != "") {
			continue
		}
		host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		if p.loopback && (u.Scheme != "http" || u.Hostname() != "127.0.0.1") {
			continue
		}
		if ip, err := netip.ParseAddr(host); err == nil {
			if !p.allows(ip) {
				continue
			}
		} else if !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") {
			continue
		}
		key := u.String()
		if seen[key] {
			continue
		}
		seen[key] = true
		ret = append(ret, []string{key})
		if len(ret) == 16 {
			break
		}
	}
	return ret
}

var errBlocked = errors.New("已拦截不安全的 Tracker 地址")

// Unlike the peer blocklist, tracker checks also refresh the NAS's own
// addresses at the point of use (e.g. after an IPv6 prefix change).
func (p networkPolicy) trackerAllowed(addr netip.Addr) bool {
	if allowed := p.allows(addr); !allowed || p.loopback {
		return allowed
	}
	current := newPolicy(false)
	return current.local != nil && !current.local[addr.Unmap()]
}

// Dialer.Control sees the actual numeric destination after DNS, including on
// redirects. Never trust an earlier name lookup to protect the NAS network.
func (p networkPolicy) dial(ctx context.Context, network, address string) (net.Conn, error) {
	d := net.Dialer{Timeout: 10 * time.Second, Control: func(_, addr string, _ syscall.RawConn) error {
		target, err := netip.ParseAddrPort(addr)
		if err != nil || !p.trackerAllowed(target.Addr()) {
			return errBlocked
		}
		return nil
	}}
	return d.DialContext(ctx, network, address)
}

func (p networkPolicy) listenPacket(network, addr string) (net.PacketConn, error) {
	conn, err := net.ListenPacket(network, addr)
	if err != nil {
		return nil, err
	}
	return &trackerSocket{conn, p}, nil
}

type trackerSocket struct {
	net.PacketConn
	policy networkPolicy
}

func (s trackerSocket) WriteTo(b []byte, addr net.Addr) (int, error) {
	udp, ok := addr.(*net.UDPAddr)
	if !ok || !s.policy.trackerAllowed(udp.AddrPort().Addr()) {
		return 0, errBlocked
	}
	return s.PacketConn.WriteTo(b, addr)
}
