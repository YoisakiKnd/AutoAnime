// Package client connects the two MyGo frontends to the same NAS API.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"autoanime/internal/model"
)

// A Client is immutable: a new connection cannot change the destination
// or credentials of a request that is still running.
type Client struct {
	base, password string
}

// SameOrigin uses relative paths. Go's browser transport sends same-origin
// credentials, including the Basic login used to open the page.
func SameOrigin() *Client { return &Client{} }

func New(address, password string) (*Client, error) {
	address = strings.TrimSpace(address)
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || strings.ContainsAny(address, "?#") {
		return nil, errors.New("请填写完整的服务地址，如 http://192.168.1.10:7890，不含路径和账号")
	}
	return &Client{base: u.Scheme + "://" + u.Host, password: password}, nil
}

var transport = &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c *Client) request(ctx context.Context, method, path string, payload, out any) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/api/"+path, body)
	if err != nil {
		return errors.New("请求地址无效")
	}
	if runtime.GOOS == "js" {
		req.Header.Set("js.fetch:redirect", "error")
	}
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.password != "" {
		req.SetBasicAuth("admin", c.password)
	}
	res, err := transport.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errors.New("请求超时，请刷新确认结果")
		}
		return errors.New("无法连接服务，请检查 NAS 地址和网络")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return errors.New("认证失败，请检查 admin 密码")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var problem struct{ Error string }
		if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&problem) == nil && problem.Error != "" {
			return errors.New(problem.Error)
		}
		return fmt.Errorf("服务请求失败（HTTP %d）", res.StatusCode)
	}
	if data, ok := out.(*[]byte); ok {
		*data, err = io.ReadAll(io.LimitReader(res.Body, (512<<10)+1))
		if err != nil || len(*data) > 512<<10 {
			return errors.New("读取封面失败")
		}
		return nil
	}
	if out != nil && json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(out) != nil {
		return errors.New("服务返回的数据无效或过大")
	}
	return nil
}

func (c *Client) State(ctx context.Context) (model.State, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var s model.State
	err := c.request(ctx, "GET", "state", nil, &s)
	return s, err
}

func (c *Client) Calendar(ctx context.Context) ([]model.MikanOption, error) {
	var shows []model.MikanOption
	err := c.request(ctx, "GET", "mikan/calendar", nil, &shows)
	return shows, err
}

func (c *Client) Cover(ctx context.Context, key string) ([]byte, error) {
	var data []byte
	err := c.request(ctx, "GET", "mikan/cover?key="+url.QueryEscape(key), nil, &data)
	return data, err
}

func (c *Client) SearchMikan(ctx context.Context, query string) (model.MikanSearch, error) {
	var result model.MikanSearch
	err := c.request(ctx, "GET", "mikan/search?q="+url.QueryEscape(query), nil, &result)
	return result, err
}

func (c *Client) MikanGroups(ctx context.Context, id int64) ([]model.MikanOption, error) {
	var groups []model.MikanOption
	err := c.request(ctx, "GET", "mikan/groups/"+strconv.FormatInt(id, 10), nil, &groups)
	return groups, err
}

func (c *Client) SaveSettings(ctx context.Context, v model.Settings) error {
	return c.request(ctx, "POST", "settings", v, nil)
}

func (c *Client) Files(ctx context.Context, req model.FileRequest) ([]model.TorrentFile, error) {
	var files []model.TorrentFile
	err := c.request(ctx, "POST", "preview/files", req, &files)
	return files, err
}

func (c *Client) Releases(ctx context.Context, sub model.Subscription) ([]model.Item, error) {
	var items []model.Item
	err := c.request(ctx, "POST", "preview?all=1", sub, &items)
	return items, err
}

func (c *Client) Preview(ctx context.Context, sub model.Subscription) ([]model.Item, error) {
	var items []model.Item
	err := c.request(ctx, "POST", "preview", sub, &items)
	return items, err
}

func (c *Client) Create(ctx context.Context, sub model.Subscription, backfill bool) error {
	sub.ID = 0
	return c.Save(ctx, model.SaveRequest{Subscription: sub, Backfill: backfill})
}

func (c *Client) Save(ctx context.Context, req model.SaveRequest) error {
	path := "subscriptions"
	if req.Subscription.ID != 0 {
		path += "/" + strconv.FormatInt(req.Subscription.ID, 10) + "/edit"
	}
	return c.request(ctx, "POST", path, req, nil)
}

func (c *Client) Subscription(ctx context.Context, id int64, action string) error {
	path := "subscriptions/" + strconv.FormatInt(id, 10)
	switch action {
	case "delete":
		return c.request(ctx, "DELETE", path, nil, nil)
	case "enable", "disable", "sync":
		return c.request(ctx, "POST", path+"/"+action, nil, nil)
	}
	return errors.New("不支持的订阅操作")
}

func (c *Client) Task(ctx context.Context, hash, action string) error {
	if hash == "" || strings.ContainsAny(hash, "./?#%") {
		return errors.New("任务编号无效")
	}
	switch action {
	case "pause", "resume", "retry", "organize":
		return c.request(ctx, "POST", "tasks/"+url.PathEscape(hash)+"/"+action, nil, nil)
	}
	return errors.New("不支持的下载操作")
}
