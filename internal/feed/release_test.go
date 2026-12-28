package feed

import (
	"strings"
	"testing"

	"autoanime/internal/model"
)

func TestEpisodeRecognition(t *testing.T) {
	for title, want := range map[string]int{
		"星海.S02E05.1080p": 5, "连载 第1080集": 1080,
		"星海 [2026][06][1080P]": 6, "星海-04 [x265-10bit]": 4, "星海 Season 2 - 03 [CHS]": 3, "星海 [1080]": 0,
		"[青空] 星海 S02E03v2 [1080p][简]": 3, "星海 第二季 - 05 END [1920x1080]": 5,
		"[字幕组][1月新番][星海 S2][12v3][WebRip][简繁日内封]": 12, "星海 第 6 話 720P": 6, "星海 EP.08 [CHS]": 8,
		"星海【15】[1080p]": 15, "星海 02": 2, "星海 S01E10": 0, "星海 [01-12]": 0, "星海 [01+02]": 0, "星海 第3.5话": 0,
		"星海 S02E02-E10": 0, "星海 SP [01]": 0, "星海 [03] 合集": 0, "星海 1080p [HEVC 10bit]": 0, "星海 - 12.5 [1080p]": 0,
	} {
		if got := singleEpisode(title, model.Rule{Season: 2}); got != want {
			t.Errorf("%s: got %d want %d", title, got, want)
		}
	}
	rule := model.Rule{Season: 2, From: 2, To: 5, Offset: -28, Quality: "1080p", Subtitle: "简"}
	it := model.Item{Title: "[青空] 星海 [30][1920x1080][简繁]"}
	if !Select(&it, rule) || it.Episode != 2 || it.Subtitle != "简繁" || it.Quality != "1080p" || it.Key == "" {
		t.Fatal(it)
	}
	for _, title := range []string{"星海 [29][1080p][CHS]", "星海 [34][1080p][CHS]", "星海 [31][720p][GB]", "星海 [31][1080p][繁体]"} {
		if Select(&model.Item{Title: title}, rule) {
			t.Error(title)
		}
	}
	for _, r := range []model.Rule{{Season: -1}, {Season: 100}, {From: 2}, {Season: 1, From: 4, To: 2}, {Season: 1, Series: "../data"}, {Season: 2, Series: ".."}, {Season: 2, Series: "a:b"}, {Cover: "https://evil.org/1.jpg"}, {Quality: "4K or 1080p"}, {Subtitle: "*"}} {
		if ValidateRule(r) == nil {
			t.Error(r)
		}
	}
}

func TestStrictSubtitleType(t *testing.T) {
	for title, want := range map[string]string{
		"[简日内嵌]": "内嵌", "[繁體內嵌]": "内嵌", "[CHS][HardSub]": "内嵌", "硬字幕": "内嵌",
		"简繁内封": "内封", "雙語內掛": "内封", "外掛字幕": "外挂", "外挂 ASS": "外挂",
		"CHS.mp4": "", "[MKV][ASS]": "", "非内嵌": "", "[内嵌][外挂]": "", "无简体内嵌": "", "[内嵌+内封]": "",
	} {
		it := model.Item{Title: "星海 [01] " + title}
		for _, kind := range []string{"内嵌", "内封", "外挂", ""} {
			got := Select(&it, model.Rule{Season: 1, SubtitleType: kind})
			if got != (kind == "" || kind == want) || it.SubtitleType != want || it.Key == "" {
				t.Errorf("%s, %s: %+v matched=%v", title, kind, it, got)
			}
		}
	}
	for _, title := range []string{"[CHT][简体内嵌]", "[CHS][繁體內嵌]"} {
		it := model.Item{Title: title}
		if Select(&it, model.Rule{Subtitle: "简"}) || !it.LanguageConflict || it.Subtitle != "" {
			t.Fatal(it)
		}
	}
	if ValidateRule(model.Rule{SubtitleType: "*"}) == nil {
		t.Fatal("invalid subtitle type accepted")
	}
}

func TestCalendarParsing(t *testing.T) {
	const page = `<a href="/Home/Bangumi/100">导航</a><div class="sk-bangumi" data-dayofweek="0"><li><span data-src="/images/Bangumi/202610/abc.jpg?width=400&amp;format=webp"></span><a href="/Home/Bangumi/8" title="星海 第二季">星海…</a></li></div><div class="sk-bangumi" data-dayofweek="4"><li><span data-src="https://bad.invalid/image.jpg"></span><a href="/Home/Bangumi/16">明日</a></li></div>`
	shows, err := parseCatalog(strings.NewReader(page), 0, true)
	if err != nil || len(shows) != 2 || shows[0].Name != "星海 第二季" || shows[0].Day != 0 || shows[0].Cover != "202610/abc.jpg" || shows[1].Day != 4 || shows[1].Cover != "" {
		t.Fatal(shows, err)
	}
	if _, err = New(false).Cover(t.Context(), "202610/../../evil.jpg"); err == nil {
		t.Fatal("unsafe cover")
	}
}
