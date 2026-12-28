package service

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"autoanime/internal/model"
)

func TestSettingsMigratePersistAndReset(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "autoanime.db"))
	check(t, err)
	_, err = db.Exec(schema + seriesSchema)
	check(t, err)
	check(t, db.Close())
	e := &testEngine{limit: 3}
	s := start(t, dir, e, fixed(), time.Hour)
	_, err = s.Create(t.Context(), subscription(), false)
	check(t, err)
	v := model.Settings{IntervalMinutes: 7, MaxActive: 2, SubtitleType: "内嵌", Subtitle: "简", Quality: "1080p", Exclude: "预告"}
	check(t, s.SaveSettings(t.Context(), v))
	if s.period() != 7*time.Minute || e.Limit() != 2 {
		t.Fatal("limits did not change live")
	}
	for _, bad := range []model.Settings{{IntervalMinutes: -1}, {IntervalMinutes: 1441}, {MaxActive: 33}, {Include: "("}, {SubtitleType: "both"}} {
		if s.SaveSettings(t.Context(), bad) == nil {
			t.Fatal("invalid settings", bad)
		}
	}
	check(t, s.Close())
	e = &testEngine{limit: 4}
	s = start(t, dir, e, fixed(), time.Hour)
	st := state(t, s)
	if st.Settings != v || st.Runtime.MaxActive != 4 || e.Limit() != 2 || s.period() != 7*time.Minute || st.Subscriptions[0].Rule != (model.Rule{}) || st.Subscriptions[0].Exclude != "" {
		t.Fatal(st)
	}
	check(t, s.SaveSettings(t.Context(), model.Settings{}))
	if e.Limit() != 4 || s.period() != time.Hour {
		t.Fatal("failed to restore command line defaults")
	}
}

func TestGroupPreviewAndStrictPolling(t *testing.T) {
	ctx := t.Context()
	item := func(guid, title string) model.Item {
		return model.Item{Title: title, GUID: guid, URL: "https://example.org/" + guid + ".torrent"}
	}
	items := []model.Item{item("old", "[青空] 星海 [01] 简内嵌"), item("mux", "[青空] 星海 [02] 简繁内封"), item("other", "[青空] 星海 [03] 简外挂"), item("unknown", "[青空] 星海 [04] CHS"), item("special", "[青空] 星海 [05] 简内嵌 先行版")}
	sub := subscription()
	sub.URL += "?subgroupid=611"
	sub.Rule = model.Rule{Season: 1, SubtitleType: "内嵌", Subtitle: "简"}
	sub.Exclude = "先行版"
	f := testFeed{fetch: func(_ context.Context, u string) ([]model.Item, error) {
		if u != sub.URL {
			return nil, errors.New("group URL changed")
		}
		return items, nil
	}}
	dir := t.TempDir()
	e := &testEngine{}
	s := start(t, dir, e, f, time.Hour)
	all, err := s.Releases(ctx, sub, true)
	check(t, err)
	if len(all) != 5 || !all[4].Excluded || all[0].SubtitleType != "内嵌" || all[1].SubtitleType != "内封" {
		t.Fatal(all)
	}
	matched, err := s.Preview(ctx, sub)
	check(t, err)
	if len(matched) != 1 || all[0].Key != matched[0].Key {
		t.Fatal(matched)
	}
	for _, bad := range all[1:] {
		_, err = s.Save(ctx, 0, model.SaveRequest{Subscription: sub, Selected: []string{bad.Key}})
		if !errors.Is(err, errSelection) {
			t.Fatal(err)
		}
	}
	if got := state(t, s); len(got.Subscriptions)+len(got.Tasks) != 0 {
		t.Fatal(got)
	}
	saved, err := s.Create(ctx, sub, false)
	check(t, err)
	check(t, s.Subscription(ctx, saved.ID, "sync"))
	if e.adds != 0 {
		t.Fatal("history enqueued")
	}
	check(t, s.Close())
	items = append(items, item("newmux", "星海 [02] 简内封"), item("new", "星海 [02] 简内嵌"), item("v2", "星海 [02v2] 简内嵌"), item("mix", "星海 [03] 简内嵌 + 外挂"), item("newold", "星海 [01v2] 简内嵌"))
	s = start(t, dir, &testEngine{}, f, time.Hour)
	check(t, s.Subscription(ctx, saved.ID, "sync"))
	st := state(t, s)
	if len(st.Tasks) != 1 || st.Tasks[0].Title != "星海 [02] 简内嵌" || st.Subscriptions[0].Rule != sub.Rule {
		t.Fatal(st)
	}
}

func TestChangedTargetAndPendingFilterEdit(t *testing.T) {
	ctx := t.Context()
	items := []model.Item{{Title: "星海 01 简内封", GUID: "a", URL: "https://example.org/first.torrent"}}
	var attempts int
	f := testFeed{fetch: func(context.Context, string) ([]model.Item, error) { return items, nil }, torrent: func(context.Context, string) ([]byte, error) { attempts++; return nil, errors.New("offline") }}
	s := start(t, t.TempDir(), &testEngine{}, f, time.Hour)
	sub := subscription()
	first, err := s.Preview(ctx, sub)
	check(t, err)
	items[0].URL = "https://example.org/other.torrent"
	_, err = s.Save(ctx, 0, model.SaveRequest{Subscription: sub, Selected: []string{first[0].Key}})
	if !errors.Is(err, errSelection) {
		t.Fatal(err)
	}
	sub, err = s.Create(ctx, sub, true)
	check(t, err)
	waitIdle(t, s)
	if attempts != 1 {
		t.Fatal(attempts)
	}
	items = nil
	sub.Rule.SubtitleType = "内嵌"
	_, err = s.Save(ctx, sub.ID, model.SaveRequest{Subscription: sub})
	check(t, err)
	check(t, s.Subscription(ctx, sub.ID, "sync"))
	if attempts != 1 {
		t.Fatal("retried old release after narrowing subtitle type")
	}
}
