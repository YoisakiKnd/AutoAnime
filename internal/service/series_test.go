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

func TestSeriesBaselinePicksAndEdit(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	release := func(id, title string) model.Item { return model.Item{GUID: id, Title: title, URL: id} }
	items := []model.Item{release("a", "星海 [29][1080p][简]"), release("b", "星海 [29][1080p][简繁]"), release("c", "星海 [30][1080p][繁]")}
	f := testFeed{fetch: func(context.Context, string) ([]model.Item, error) { return items, nil }}
	e := &testEngine{}
	s := start(t, dir, e, f, time.Hour)
	sub := subscription()
	sub.Rule = model.Rule{Season: 2, Offset: -28, Quality: "1080p", Subtitle: "简", Series: "星海"}
	sub, err := s.Create(ctx, sub, false)
	check(t, err)
	items = append(items, release("late", "星海 [29v2][1080p][CHS]"))
	check(t, s.Subscription(ctx, sub.ID, "sync"))
	if len(state(t, s).Tasks) != 0 {
		t.Fatal("baseline episode reissued")
	}
	p, err := s.Preview(ctx, sub)
	check(t, err)
	if len(p) != 3 || p[0].Episode != 1 || p[0].Taken {
		t.Fatal(p)
	}
	req := model.SaveRequest{Subscription: sub, Selected: []string{p[0].Key, p[1].Key}}
	req.Subscription.Name = "变更"
	if _, err = s.Save(ctx, sub.ID, req); !errors.Is(err, errSelection) {
		t.Fatal(err)
	}
	if state(t, s).Subscriptions[0].Name != sub.Name {
		t.Fatal("invalid edit committed")
	}
	req.Selected = []string{"stale-key"}
	if _, err = s.Save(ctx, sub.ID, req); !errors.Is(err, errSelection) {
		t.Fatal(err)
	}
	req.Selected = []string{p[1].Key}
	_, err = s.Save(ctx, sub.ID, req)
	check(t, err)
	waitIdle(t, s)
	items = append(items, release("d", "星海 [30][1080p][CHS]"), release("e", "星海 [30v2][1080p][简]"))
	check(t, s.Subscription(ctx, sub.ID, "sync"))
	p, err = s.Preview(ctx, sub)
	check(t, err)
	for _, it := range p {
		if !it.Taken {
			t.Fatal(it)
		}
	}
	st := state(t, s)
	if len(st.Tasks) != 2 || e.adds != 2 || st.Tasks[0].Hash != "d" || st.Tasks[1].Hash != "b" || st.Tasks[0].Episode != 2 || st.Tasks[1].Season != 2 || st.Tasks[0].Series != "星海" {
		t.Fatal(st)
	}
	check(t, s.Close())
	s = start(t, dir, &testEngine{}, f, time.Hour)
	check(t, s.Subscription(ctx, sub.ID, "sync"))
	st = state(t, s)
	if len(st.Tasks) != 2 || st.Subscriptions[0].Rule != sub.Rule || st.Subscriptions[0].Name != "变更" {
		t.Fatal(st)
	}
}

func TestSeriesBackfillAndSeasonIsolation(t *testing.T) {
	items := []model.Item{{GUID: "a", URL: "a", Title: "星海 [01]"}, {GUID: "b", URL: "b", Title: "星海 [01]"}, {GUID: "c", URL: "c", Title: "星海 [02]"}}
	f := testFeed{fetch: func(context.Context, string) ([]model.Item, error) { return items, nil }}
	s := start(t, t.TempDir(), &testEngine{}, f, time.Hour)
	sub := subscription()
	sub.Rule.Season = 1
	p, err := s.Preview(t.Context(), sub)
	check(t, err)
	sub, err = s.Save(t.Context(), 0, model.SaveRequest{Subscription: sub, Selected: []string{p[1].Key}})
	check(t, err)
	waitIdle(t, s)
	if st := state(t, s); len(st.Tasks) != 1 || st.Tasks[0].Hash != "b" {
		t.Fatal(st)
	}
	_, err = s.Save(t.Context(), sub.ID, model.SaveRequest{Subscription: sub, Backfill: true})
	check(t, err)
	waitIdle(t, s)
	if st := state(t, s); len(st.Tasks) != 2 || st.Tasks[0].Hash != "c" {
		t.Fatal(st)
	}
	sub.Rule.Season = 2
	items = []model.Item{{GUID: "new", URL: "new", Title: "星海 S02E01"}}
	_, err = s.Save(t.Context(), sub.ID, model.SaveRequest{Subscription: sub, Backfill: true})
	check(t, err)
	waitIdle(t, s)
	if st := state(t, s); len(st.Tasks) != 3 || st.Tasks[0].Season != 2 {
		t.Fatal(st)
	}
}

type failingOrganizer struct{ fail bool }

func (o *failingOrganizer) Organize(_ context.Context, _ string, t model.Task, _ []byte) (string, error) {
	if o.fail {
		return "", errors.New("空间不足")
	}
	return t.Series + "/success.mkv", nil
}

func TestLibraryRetryIndependentOfDownload(t *testing.T) {
	e := &testEngine{}
	s := start(t, t.TempDir(), e, fixed(model.Item{Title: "星海 [01]", GUID: "a", URL: "a"}), time.Hour)
	sub := subscription()
	sub.Rule = model.Rule{Season: 1, Series: "星海"}
	_, err := s.Create(t.Context(), sub, true)
	check(t, err)
	waitIdle(t, s)
	media := &failingOrganizer{fail: true}
	check(t, s.organizeCompleted(media, ""))
	if state(t, s).Tasks[0].LibraryError != "" {
		t.Fatal("exported incomplete task")
	}
	e.mu.Lock()
	e.status["a"] = "completed"
	e.mu.Unlock()
	check(t, s.organizeCompleted(media, ""))
	if task := state(t, s).Tasks[0]; task.LibraryError != "空间不足" || task.Status != "completed" || task.Error != "" {
		t.Fatal(task)
	}
	media.fail = false
	check(t, s.Task(t.Context(), "a", "organize"))
	check(t, s.organizeCompleted(media, ""))
	if task := state(t, s).Tasks[0]; task.LibraryPath != "星海/success.mkv" || task.LibraryError != "" || e.adds != 1 {
		t.Fatal(task)
	}
}

func TestVersionOneMigration(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "autoanime.db"))
	check(t, err)
	_, err = db.Exec(schema)
	check(t, err)
	_, err = db.Exec(`INSERT INTO subscriptions(name,url,include,exclude,last_check) VALUES ('旧订阅','https://example.org','','',''); INSERT INTO entries VALUES(1,'old','',''); INSERT INTO tasks(hash,subscription_id,title,metadata) VALUES ('a',1,'原任务',x'61'); INSERT INTO accepted VALUES('accepted','a')`)
	check(t, err)
	check(t, db.Close())
	s := start(t, dir, &testEngine{}, fixed(episode("old", "b"), episode("accepted", "c"), episode("new", "d")), time.Hour)
	check(t, s.Subscription(t.Context(), 1, "sync"))
	st := state(t, s)
	if len(st.Tasks) != 2 || st.Tasks[1].Hash != "a" || st.Tasks[0].Hash != "d" || st.Subscriptions[0].Rule != (model.Rule{}) {
		t.Fatal(st)
	}
}
