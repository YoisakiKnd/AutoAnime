// Package api exposes the same authenticated service to the MyGo clients
// running on the desktop and in the embedded browser app.
package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"

	"autoanime/internal/feed"
	"autoanime/internal/model"
	"autoanime/internal/web"
)

// Service returns user-facing, sanitized errors for commands and previews.
type Service interface {
	State(context.Context) (model.State, error)
	Releases(context.Context, model.Subscription, bool) ([]model.Item, error)
	Files(context.Context, model.FileRequest) ([]model.TorrentFile, error)
	SaveSettings(context.Context, model.Settings) error
	Save(context.Context, int64, model.SaveRequest) (model.Subscription, error)
	Subscription(context.Context, int64, string) error
	Task(context.Context, string, string) error
}

type mikanCatalog interface {
	Calendar(context.Context) ([]model.MikanOption, error)
	Cover(context.Context, string) ([]byte, error)
	SearchMikan(context.Context, string) (model.MikanSearch, error)
	MikanGroups(context.Context, int64) ([]model.MikanOption, error)
}

type server struct {
	svc   Service
	mikan mikanCatalog
}

func New(svc Service, password string) http.Handler {
	// Catalog lookups never need access to a user's private RSS hosts.
	return server{svc: svc, mikan: feed.New(false)}.handler(password)
}

func (s server) handler(password string) http.Handler {
	mux := http.NewServeMux()
	web.Register(mux)
	// Register paths separately from methods to keep 405s in the JSON format.
	route := func(path, method string, h http.HandlerFunc) {
		mux.HandleFunc("/api/"+path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != method {
				w.Header().Set("Allow", method)
				problem(w, 405, "此接口不支持该请求方法")
				return
			}
			h(w, r)
		})
	}
	route("state", "GET", s.state)
	route("settings", "POST", s.settings)
	route("mikan/search", "GET", s.searchMikan)
	route("mikan/calendar", "GET", s.calendar)
	route("mikan/cover", "GET", s.cover)
	route("mikan/groups/{id}", "GET", s.mikanGroups)
	route("preview", "POST", s.preview)
	route("preview/files", "POST", s.files)
	route("subscriptions", "POST", s.create)
	route("subscriptions/{id}/{action}", "POST", s.subscription)
	route("subscriptions/{id}", "DELETE", s.subscription)
	route("tasks/{hash}/{action}", "POST", s.task)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { problem(w, 404, "请求的页面或接口不存在") })
	return protect(mux, password)
}

func protect(next http.Handler, password string) http.Handler {
	required := password != ""
	expected := sha256.Sum256([]byte(password))
	csrf := http.NewCrossOriginProtection()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if required {
			user, pass, ok := r.BasicAuth()
			have := sha256.Sum256([]byte(pass))
			if !ok || user != "admin" || subtle.ConstantTimeCompare(have[:], expected[:]) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="AutoAnime", charset="UTF-8"`)
				problem(w, 401, "请使用 admin 和服务密码登录")
				return
			}
		} else if !localHost(r.Host) {
			// Loopback binding alone does not protect against DNS rebinding.
			problem(w, 403, "未设置密码时只能通过本机回环地址访问")
			return
		}
		if csrf.Check(r) != nil {
			problem(w, 403, "不允许跨站操作")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func localHost(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return strings.EqualFold(host, "localhost") || net.ParseIP(strings.Trim(host, "[]")).IsLoopback()
}

func (s server) state(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.State(r.Context())
	if err != nil {
		problem(w, 500, "读取追番状态失败，请检查数据目录和数据库")
		return
	}
	if v.Subscriptions == nil {
		v.Subscriptions = []model.Subscription{}
	}
	if v.Tasks == nil {
		v.Tasks = []model.Task{}
	}
	respond(w, 200, v)
}

func (s server) calendar(w http.ResponseWriter, r *http.Request) {
	shows, err := s.mikan.Calendar(r.Context())
	if err != nil {
		problem(w, 502, err.Error())
		return
	}
	respond(w, 200, shows)
}

func (s server) cover(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if !feed.ValidCover(key) {
		problem(w, 400, "无效的蜜柑封面编号")
		return
	}
	data, err := s.mikan.Cover(r.Context(), key)
	if err != nil {
		problem(w, 502, "获取封面失败")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Write(data)
}

func (s server) searchMikan(w http.ResponseWriter, r *http.Request) {
	result, err := s.mikan.SearchMikan(r.Context(), r.URL.Query().Get("q"))
	if errors.Is(err, feed.ErrMikanQuery) {
		problem(w, 400, err.Error())
		return
	}
	if err != nil {
		problem(w, 502, err.Error())
		return
	}
	respond(w, 200, result)
}

func (s server) mikanGroups(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, 400, "无效的蜜柑番剧编号")
		return
	}
	groups, err := s.mikan.MikanGroups(r.Context(), id)
	if err != nil {
		problem(w, 502, "获取字幕组失败，仍可选「全部字幕组」后按标题筛选。"+err.Error())
		return
	}
	respond(w, 200, groups)
}

func (s server) settings(w http.ResponseWriter, r *http.Request) {
	if v := readJSON[model.Settings](w, r); v != nil {
		finish(w, s.svc.SaveSettings(r.Context(), *v))
	}
}

func (s server) files(w http.ResponseWriter, r *http.Request) {
	req := readJSON[model.FileRequest](w, r)
	if req == nil {
		return
	}
	files, err := s.svc.Files(r.Context(), *req)
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	respond(w, 200, files)
}

func (s server) preview(w http.ResponseWriter, r *http.Request) {
	sub := readJSON[model.Subscription](w, r)
	if sub == nil {
		return
	}
	items, err := s.svc.Releases(r.Context(), *sub, r.URL.Query().Get("all") == "1")
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	if items == nil {
		items = []model.Item{}
	}
	respond(w, 200, items)
}

func (s server) create(w http.ResponseWriter, r *http.Request) {
	s.save(w, r, 0)
}

func (s server) save(w http.ResponseWriter, r *http.Request, id int64) {
	input := readJSON[model.SaveRequest](w, r)
	if input == nil {
		return
	}
	sub, err := s.svc.Save(r.Context(), id, *input)
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	if id == 0 {
		respond(w, 201, sub)
	} else {
		respond(w, 200, sub)
	}
}

func (s server) subscription(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "订阅编号无效")
		return
	}
	action := r.PathValue("action")
	if r.Method == http.MethodDelete {
		action = "delete"
	} else if action == "edit" {
		s.save(w, r, id)
		return
	} else if action != "sync" && action != "enable" && action != "disable" {
		problem(w, 404, "不支持该订阅操作")
		return
	}
	finish(w, s.svc.Subscription(r.Context(), id, action))
}

func (s server) task(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	if len(hash) != 40 {
		problem(w, 400, "任务哈希无效")
		return
	}
	if _, err := hex.DecodeString(hash); err != nil {
		problem(w, 400, "任务哈希无效")
		return
	}
	action := r.PathValue("action")
	if action != "pause" && action != "resume" && action != "retry" && action != "organize" {
		problem(w, 404, "不支持该下载操作")
		return
	}
	finish(w, s.svc.Task(r.Context(), strings.ToLower(hash), action))
}

func finish(w http.ResponseWriter, err error) {
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

const bodyLimit = 64 << 10

func readJSON[T any](w http.ResponseWriter, r *http.Request) *T {
	typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || typ != "application/json" {
		problem(w, 415, "请使用 application/json 提交请求")
		return nil
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, bodyLimit))
	dec.DisallowUnknownFields()
	var v *T
	err = dec.Decode(&v)
	if err == nil && v != nil {
		if err = dec.Decode(new(any)); err == io.EOF {
			return v
		}
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		problem(w, 413, "请求正文不能超过 64 KiB")
	} else {
		problem(w, 400, "请求格式无效，请提交单个 JSON 对象并检查字段")
	}
	return nil
}

func problem(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
