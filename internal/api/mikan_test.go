package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"autoanime/internal/client"
	"autoanime/internal/model"
)

type catalogStub struct{}

func (catalogStub) Calendar(context.Context) ([]model.MikanOption, error) {
	return []model.MikanOption{{Day: 3, Name: "星海", Cover: "202610/abc.jpg"}}, nil
}
func (catalogStub) Cover(_ context.Context, key string) ([]byte, error) { return []byte(key), nil }

func (catalogStub) SearchMikan(_ context.Context, q string) (model.MikanSearch, error) {
	return model.MikanSearch{KeywordURL: "https://mikanani.me/RSS/Search", Shows: []model.MikanOption{{ID: 9, Name: q}}}, nil
}
func (catalogStub) MikanGroups(_ context.Context, id int64) ([]model.MikanOption, error) {
	if id != 9 {
		return nil, errors.New("蜜柑暂时不可用")
	}
	return []model.MikanOption{{ID: 6, Name: "青空"}}, nil
}

func TestMikanAPI(t *testing.T) {
	h := server{svc: &fake{}, mikan: catalogStub{}}.handler("pass")
	for _, path := range []string{"/api/mikan/search?q=abc", "/api/mikan/groups/9", "/api/mikan/calendar", "/api/mikan/cover?key=202610/abc.jpg"} {
		check(t, h, request("GET", path, ""), 401)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	api, err := client.New(srv.URL, "pass")
	if err != nil {
		t.Fatal(err)
	}
	const q = "星海 + A&B"
	calendar, err := api.Calendar(t.Context())
	if err != nil || len(calendar) != 1 || calendar[0].Day != 3 {
		t.Fatal(calendar, err)
	}
	data, err := api.Cover(t.Context(), calendar[0].Cover)
	if err != nil || string(data) != "202610/abc.jpg" {
		t.Fatal(string(data), err)
	}
	results, err := api.SearchMikan(t.Context(), q)
	if err != nil || len(results.Shows) != 1 || results.Shows[0].Name != q {
		t.Fatal(results, err)
	}
	groups, err := api.MikanGroups(t.Context(), results.Shows[0].ID)
	if err != nil || len(groups) != 1 || groups[0].Name != "青空" {
		t.Fatal(groups, err)
	}
	public := New(&fake{}, "")
	for _, path := range []string{"/api/mikan/search?q=%20", "/api/mikan/groups/0", "/api/mikan/groups/evil.invalid", "/api/mikan/cover?key=https://example.org", "/api/mikan/cover?key=202610/../abc.jpg"} {
		check(t, public, request("GET", path, ""), 400)
	}
	check(t, server{svc: &fake{}, mikan: catalogStub{}}.handler(""), request("GET", "/api/mikan/groups/99", ""), 502)
	check(t, public, request("POST", "/api/mikan/search", ""), 405)
}
