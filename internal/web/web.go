// Package web serves the browser client built into the NAS executable.
package web

import (
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
)

//go:embed index.html boot.js all:dist
var assets embed.FS

// Register only the public files. A source checkout can run the API before
// building the browser client; dist/.keep makes the embed pattern valid.
func Register(mux *http.ServeMux) {
	page := template.Must(template.ParseFS(assets, "index.html"))
	_, wasmErr := fs.Stat(assets, "dist/app.wasm.gz")
	_, jsErr := fs.Stat(assets, "dist/wasm_exec.js")
	ready := wasmErr == nil && jsErr == nil
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		_ = page.Execute(w, ready)
	})
	if ready {
		mux.Handle("GET /app.wasm", file(assets, "dist/app.wasm.gz", "application/wasm"))
		mux.Handle("GET /wasm_exec.js", file(assets, "dist/wasm_exec.js", "text/javascript; charset=utf-8"))
		mux.Handle("GET /boot.js", file(assets, "boot.js", "text/javascript; charset=utf-8"))
	}
}

// Stream from the embedded file instead of keeping a second, expanded WASM
// image resident. Both representations share a weak validator.
func file(fsys fs.FS, name, typ string) http.HandlerFunc {
	f, err := fsys.Open(name)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		panic(err)
	}
	etag := fmt.Sprintf("W/\"%x\"", h.Sum(nil))
	compressed := strings.HasSuffix(name, ".gz")
	return func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Type", typ)
		header.Set("Cache-Control", "private, no-cache")
		header.Set("ETag", etag)
		if compressed {
			header.Add("Vary", "Accept-Encoding")
		}
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		f, err := fsys.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		var src io.Reader = f
		if compressed && !acceptsGzip(r.Header.Get("Accept-Encoding")) {
			plain, err := gzip.NewReader(f)
			if err != nil {
				http.Error(w, "无法读取网页客户端", http.StatusInternalServerError)
				return
			}
			defer plain.Close()
			src = plain
		} else {
			if compressed {
				header.Set("Content-Encoding", "gzip")
			}
			header.Set("Content-Length", strconv.FormatInt(size, 10))
		}
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, src)
		}
	}
}

func acceptsGzip(value string) bool {
	for coding := range strings.SplitSeq(value, ",") {
		name, params, _ := strings.Cut(coding, ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			if params == "" {
				return true
			}
			_, q, _ := strings.Cut(params, "=")
			weight, _ := strconv.ParseFloat(strings.TrimSpace(q), 64)
			return weight > 0
		}
	}
	return false
}
