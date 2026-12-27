package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

type options struct {
	bind, data, downloads, library, password string
	interval                                 time.Duration
	maxActive                                int
	allowPrivate                             bool
}

var passwordRequired = errors.New("监听非回环地址前，请先设置环境变量 AUTOANIME_PASSWORD")

func parse(args []string, password string, output io.Writer) (options, error) {
	cfg := options{password: password}
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&cfg.bind, "bind", "127.0.0.1:7890", "HTTP 监听地址（主机:端口）")
	flags.StringVar(&cfg.data, "data", "./data", "数据库目录")
	flags.StringVar(&cfg.downloads, "downloads", "./downloads", "下载目录")
	flags.StringVar(&cfg.library, "library", "", "单番整理目录，默认在下载目录下的 媒体库（按订阅开启）")
	flags.DurationVar(&cfg.interval, "interval", 15*time.Minute, "订阅检查间隔，如 15m 或 1h")
	flags.IntVar(&cfg.maxActive, "max-active", 3, "同时下载的任务上限")
	flags.BoolVar(&cfg.allowPrivate, "allow-private-feeds", false, "允许订阅和种子链接访问内网（仅用于可信自建源）")
	flags.Usage = func() {
		fmt.Fprintln(output, "用法：autoanime serve [选项]")
		fmt.Fprintln(output, "用户名 admin；密码由 AUTOANIME_PASSWORD 设置，非回环地址必须设置。跨机访问请配置 HTTPS 反向代理。")
		flags.PrintDefaults()
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		flags.Usage()
		return cfg, flag.ErrHelp
	}
	if args[0] != "serve" {
		return cfg, errors.New("未知命令，请使用 autoanime serve --help 查看用法")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return cfg, err
	}
	if flags.NArg() != 0 {
		return cfg, errors.New("存在多余参数，请使用 autoanime serve --help 查看用法")
	}
	if cfg.maxActive < 1 || cfg.interval <= 0 {
		return cfg, errors.New("--max-active 和 --interval 必须大于零")
	}
	if strings.TrimSpace(cfg.data) == "" || strings.TrimSpace(cfg.downloads) == "" {
		return cfg, errors.New("数据和下载目录不能为空")
	}
	host, port, err := net.SplitHostPort(cfg.bind)
	if err != nil || port == "" {
		return cfg, errors.New("--bind 请使用主机:端口格式，如 127.0.0.1:7890")
	}
	if password != "" && strings.TrimSpace(password) == "" {
		return cfg, errors.New("AUTOANIME_PASSWORD 不能仅含空白字符")
	}
	if password == "" && !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback() {
		return cfg, passwordRequired
	}
	return cfg, nil
}
