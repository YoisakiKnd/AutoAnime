package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestOptions(t *testing.T) {
	cfg, err := parse([]string{"serve"}, "", io.Discard)
	if err != nil || cfg.bind != "127.0.0.1:7890" || cfg.data != "./data" || cfg.downloads != "./downloads" || cfg.interval != 15*time.Minute || cfg.maxActive != 3 || cfg.allowPrivate {
		t.Fatal(cfg, err)
	}
	for _, bind := range []string{":7890", "0.0.0.0:7890", "[::]:7890", "192.168.1.2:7890", "nas.local:7890"} {
		args := []string{"serve", "--bind", bind}
		if _, err = parse(args, "", io.Discard); !errors.Is(err, passwordRequired) {
			t.Fatalf("%s: %v", bind, err)
		}
		if _, err = parse(args, "ok", io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err = parse([]string{"serve", "--bind", "[::1]:7890", "--allow-private-feeds", "--max-active", "1", "--interval", "5m"}, "", io.Discard)
	if err != nil || !cfg.allowPrivate || cfg.maxActive != 1 || cfg.interval != 5*time.Minute {
		t.Fatal(cfg, err)
	}
	for _, arg := range []string{"--interval=-1s", "--max-active=0", "--data=", "--downloads=", "--bind=bogus", "extra"} {
		if _, err = parse([]string{"serve", arg}, "", io.Discard); err == nil {
			t.Fatal(arg)
		}
	}
	var out bytes.Buffer
	_, err = parse([]string{"serve", "--help"}, "do-not-print-this", &out)
	if !errors.Is(err, flag.ErrHelp) || strings.Contains(out.String(), "do-not-print-this") {
		t.Fatal(err, out.String())
	}
}

func TestHTTPShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cancel()
			<-r.Context().Done()
			w.WriteHeader(204)
		}))
	}()
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatal(resp.Status)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not drain")
	}
}
