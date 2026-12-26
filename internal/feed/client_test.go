package feed

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDestinationPolicy(t *testing.T) {
	c := New(false)
	for _, host := range []string{
		"localhost.", "sub.localhost", "nas.LOCAL", "127.0.0.2:8080", "0.0.0.0", "0.2.3.4", "10.0.0.1",
		"100.64.0.1", "169.254.169.254", "172.16.1.1", "192.168.1.1", "198.18.0.1", "224.0.0.1", "255.255.255.255",
		"[::]", "[::1]", "[::ffff:127.0.0.1]", "[fd00::1]", "[fe80::1]", "[64:ff9b::7f00:1]", "[2002:7f00:1::]", "[2001:db8::1]",
	} {
		if err := c.checkURL(&url.URL{Scheme: "https", Host: host}); !errors.Is(err, errPrivate) {
			t.Errorf("%s not blocked: %v", host, err)
		}
	}
	for _, host := range []string{"mikan.example", "acg.example:443", "1.1.1.1", "[2606:4700:4700::1111]"} {
		if err := c.checkURL(&url.URL{Scheme: "https", Host: host}); err != nil {
			t.Errorf("%s: %v", host, err)
		}
	}
	for _, raw := range []string{"file:///tmp/a.torrent", "ftp://host/file", "magnet:?xt=secret", "//example/a", "http:///a", "http://example/%xz", "https://user:secret@example/"} {
		if _, err := New(true).Torrent(t.Context(), raw); !errors.Is(err, errURL) {
			t.Errorf("invalid input error: %v", err)
		}
	}
}

func TestDialGuard(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("contacted private server") }))
	defer s.Close()
	c := New(false)
	if _, err := c.Fetch(t.Context(), s.URL); !errors.Is(err, errPrivate) {
		t.Errorf("private Fetch: %v", err)
	}
	if _, err := c.Torrent(t.Context(), s.URL); !errors.Is(err, errPrivate) {
		t.Errorf("private Torrent: %v", err)
	}
	// Bypass the URL check, as if a hostname resolved to loopback after validation.
	tr := c.http.Transport.(*http.Transport)
	if tr.Proxy != nil {
		t.Fatal("environment proxy would bypass destination validation")
	}
	conn, err := tr.DialContext(t.Context(), "tcp", s.Listener.Addr().String())
	if conn != nil {
		conn.Close()
	}
	if !errors.Is(err, errPrivate) {
		t.Errorf("unguarded TCP dial: %v", err)
	}
}

func TestRedirectPolicy(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/redirect" {
			t.Error("followed blocked redirect")
			return
		}
		http.Redirect(w, r, "http://127.0.0.1/local?token=secret", http.StatusFound)
	}))
	defer s.Close()
	c := New(false)
	// Map the initial public hostname to the local fixture without external DNS.
	c.http.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, s.Listener.Addr().String())
	}
	_, err := c.Torrent(t.Context(), "http://feed.example/redirect")
	if !errors.Is(err, errPrivate) {
		t.Errorf("redirect: %v", err)
	}
}

func TestErrorsRedacted(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, r.URL.String(), http.StatusFound) })
	mux.HandleFunc("/scheme", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "file:///secret", http.StatusFound) })
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "secret", http.StatusUnauthorized) })
	mux.HandleFunc("/rss", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "<rss><channel><secret></bad>") })
	mux.HandleFunc("/empty", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/truncated", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		io.WriteString(w, "secret")
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	c := New(true)
	for path, want := range map[string]string{
		"/loop": errRedirect.Error(), "/scheme": errURL.Error(), "/status": "HTTP 401", "/rss": errRSS.Error(), "/empty": "空内容", "/truncated": "请求失败",
	} {
		_, err := c.Fetch(t.Context(), s.URL+path+"?token=secret")
		if err == nil || strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", path, err)
		}
	}
}

func TestTimeoutAndCancellation(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer s.Close()
	c := New(true)
	if c.http.Timeout <= 0 {
		t.Fatal("missing timeout")
	}
	c.http.Timeout = 100 * time.Millisecond
	_, err := c.Torrent(t.Context(), s.URL+"?token=secret")
	if !errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "secret") {
		t.Errorf("timeout: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Fetch(ctx, s.URL); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
}

func TestResponseLimit(t *testing.T) {
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	zw.Write(make([]byte, max(maxRSS, maxTorrent)+1))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(compressed.Bytes())
	}))
	defer s.Close()
	c := New(true)
	if _, err := c.Fetch(t.Context(), s.URL); err == nil || !strings.Contains(err.Error(), "上限") {
		t.Errorf("Fetch: %v", err)
	}
	if _, err := c.Torrent(t.Context(), s.URL); err == nil || !strings.Contains(err.Error(), "上限") {
		t.Errorf("Torrent: %v", err)
	}
}
