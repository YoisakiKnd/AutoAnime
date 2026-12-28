package model

import "strings"

// Zero limits inherit the command-line values. Version defaults are copied
// to a new draft, never read during a poll of an existing subscription.
type Settings struct {
	IntervalMinutes int    `json:"interval_minutes"`
	MaxActive       int    `json:"max_active"`
	Quality         string `json:"quality"`
	Subtitle        string `json:"subtitle"`
	SubtitleType    string `json:"subtitle_type"`
	Include         string `json:"include"`
	Exclude         string `json:"exclude"`
}

type Runtime struct {
	Interval  string `json:"interval"`
	MaxActive int    `json:"max_active"`
	Downloads string `json:"downloads"`
	Library   string `json:"library"`
}

func (s Settings) Apply(sub *Subscription) {
	sub.Rule.Quality, sub.Rule.Subtitle, sub.Rule.SubtitleType = s.Quality, s.Subtitle, s.SubtitleType
	sub.Include, sub.Exclude = s.Include, s.Exclude
}

// The server annotates the RSS snapshot once; the editor can then refine
// versions immediately using exactly the predicate used by the scheduler.
func (r Rule) Rejection(it Item) string {
	switch {
	case it.Excluded:
		return "正则过滤"
	case r.SubtitleType != "" && it.SubtitleType == "":
		return "字幕类型不明"
	case r.SubtitleType != "" && it.SubtitleType != r.SubtitleType:
		return "字幕类型不符"
	case r.Quality != "" && it.Quality == "":
		return "未标分辨率"
	case r.Quality != "" && r.Quality != it.Quality:
		return "分辨率不符"
	case r.Subtitle != "" && it.LanguageConflict:
		return "语言标记冲突"
	case !strings.Contains(it.Subtitle, r.Subtitle):
		return "字幕语言不符"
	case r.Season > 0 && it.Episode == 0:
		return "非单集或超出范围"
	}
	return ""
}
