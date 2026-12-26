package web

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestWASM(t *testing.T) {
	raw := []byte("sample wasm")
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, err := z.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	h := file(fstest.MapFS{"app.wasm.gz": {Data: buf.Bytes()}}, "app.wasm.gz", "application/wasm")
	get := func(method, coding, etag string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/app.wasm", nil)
		r.Header.Set("Accept-Encoding", coding)
		r.Header.Set("If-None-Match", etag)
		h.ServeHTTP(w, r)
		return w
	}
	w := get("GET", "br, gzip, deflate", "")
	if w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Content-Type") != "application/wasm" || !bytes.Equal(w.Body.Bytes(), buf.Bytes()) {
		t.Fatal(w)
	}
	etag := w.Header().Get("ETag")
	if etag == "" || w.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatal(w.Header())
	}
	if w = get("GET", "gzip", etag); w.Code != 304 || w.Body.Len() != 0 {
		t.Fatal(w)
	}
	if w = get("HEAD", "gzip", ""); w.Code != 200 || w.Body.Len() != 0 {
		t.Fatal(w)
	}
	for _, enc := range []string{"", "gzip;q=0", "identity"} {
		w = get("GET", enc, "")
		if w.Header().Get("Content-Encoding") != "" || !bytes.Equal(w.Body.Bytes(), raw) {
			t.Fatal(w)
		}
	}
}

func TestIndex(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(w.Body.String(), "AutoAnime") || w.Header().Get("Content-Security-Policy") == "" {
		t.Fatal(w)
	}
	built := strings.Contains(w.Body.String(), "boot.js")
	if !built && !strings.Contains(w.Body.String(), "未打包") {
		t.Fatal(w.Body.String())
	}
	for _, p := range []string{"/app.wasm", "/wasm_exec.js", "/boot.js"} {
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		if (w.Code == 200) != built {
			t.Fatal(p, w.Code)
		}
	}
}
