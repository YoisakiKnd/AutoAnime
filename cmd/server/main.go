// Command autoanime runs the NAS service and its embedded browser client.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"autoanime/internal/api"
	"autoanime/internal/engine"
	"autoanime/internal/feed"
	"autoanime/internal/service"
)

func main() {
	cfg, err := parse(os.Args[1:], os.Getenv("AUTOANIME_PASSWORD"), os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err = run(ctx, cfg)
		stop()
	}
	if err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, cfg options) (err error) {
	ln, err := net.Listen("tcp", cfg.bind)
	if err != nil {
		return fmt.Errorf("监听失败，请确认地址和端口：%w", err)
	}
	defer ln.Close()
	// Check the actual socket too, including any resolution of localhost.
	if cfg.password == "" && !ln.Addr().(*net.TCPAddr).IP.IsLoopback() {
		return passwordRequired
	}
	if cfg.allowPrivate {
		log.Print("警告：已允许订阅和种子链接访问内网，请只添加可信来源")
	}
	e, err := engine.New(cfg.downloads, cfg.maxActive)
	if err != nil {
		return fmt.Errorf("启动下载引擎失败：%w", err)
	}
	defer func() { err = errors.Join(err, e.Close()) }()
	svc, err := service.Open(ctx, service.Config{DataDir: cfg.data, DownloadDir: cfg.downloads, LibraryDir: cfg.library, Interval: cfg.interval}, e, feed.New(cfg.allowPrivate))
	if err != nil {
		return fmt.Errorf("打开追番服务失败：%w", err)
	}
	// Close the service and its background jobs before the download engine.
	defer func() { err = errors.Join(err, svc.Close()) }()
	log.Printf("AutoAnime 正在监听 http://%s/", ln.Addr())
	return serve(ctx, ln, api.New(svc, cfg.password))
}

func serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := http.Server{
		Handler:           h,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		_ = srv.Close()
		return fmt.Errorf("HTTP 服务异常退出：%w", err)
	case <-ctx.Done():
		log.Print("正在停止 AutoAnime…")
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			_ = srv.Close()
			return fmt.Errorf("HTTP 服务未能正常停止：%w", err)
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
