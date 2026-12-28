// Package model defines the shared wire format for the server, desktop and web clients.
package model

type Subscription struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Include   string `json:"include"`
	Exclude   string `json:"exclude"`
	Enabled   bool   `json:"enabled"`
	LastCheck string `json:"last_check"`
	LastError string `json:"last_error"`
	Rule      Rule   `json:"rule"`
}

// A nonzero season opts a single-show feed into episode matching. Zero
// preserves generic RSS behaviour, including existing subscriptions.
type Rule struct {
	Season       int    `json:"season"`
	Offset       int    `json:"offset"`
	From         int    `json:"from"`
	To           int    `json:"to"`
	Quality      string `json:"quality"`
	Subtitle     string `json:"subtitle"`
	SubtitleType string `json:"subtitle_type,omitempty"`
	Series       string `json:"series"` // nonempty: export completed video to this series
	Cover        string `json:"cover,omitempty"`
}

// MikanOption identifies a series or a subtitle group and its public RSS feed.
type MikanOption struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Cover string `json:"cover,omitempty"`
	Day   int    `json:"day,omitempty"`
}

type MikanSearch struct {
	KeywordURL string        `json:"keyword_url"`
	Shows      []MikanOption `json:"shows"`
}

type Item struct {
	GUID             string `json:"guid"`
	Title            string `json:"title"`
	URL              string `json:"url"`
	Key              string `json:"key,omitempty"`
	Episode          int    `json:"episode,omitempty"`
	Quality          string `json:"quality,omitempty"`
	Subtitle         string `json:"subtitle,omitempty"`
	LanguageConflict bool   `json:"language_conflict,omitempty"`
	SubtitleType     string `json:"subtitle_type,omitempty"`
	Size             int64  `json:"size,omitempty"`
	Published        string `json:"published,omitempty"`
	Excluded         bool   `json:"excluded,omitempty"` // include/exclude regexes, before version filters
	Taken            bool   `json:"taken,omitempty"`
}

type FileRequest struct {
	URL string `json:"url"` // feed, never a client-supplied torrent URL
	Key string `json:"key"`
}

type TorrentFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type SaveRequest struct {
	Subscription Subscription `json:"subscription"`
	Backfill     bool         `json:"backfill"`
	Selected     []string     `json:"selected,omitempty"`
}

type Task struct {
	Hash           string `json:"hash"`
	Title          string `json:"title"`
	Status         string `json:"status"`
	Error          string `json:"error"`
	SubscriptionID int64  `json:"subscription_id"`
	Season         int    `json:"season,omitempty"`
	Episode        int    `json:"episode,omitempty"`
	Series         string `json:"series,omitempty"`
	LibraryPath    string `json:"library_path,omitempty"`
	LibraryError   string `json:"library_error,omitempty"`
	Size           int64  `json:"size"`
	Downloaded     int64  `json:"downloaded"`
	Speed          int64  `json:"speed"`
}

type State struct {
	Subscriptions []Subscription `json:"subscriptions"`
	Tasks         []Task         `json:"tasks"`
	Settings      Settings       `json:"settings"`
	Runtime       Runtime        `json:"runtime"`
}

type Progress struct {
	Status     string `json:"status"`
	Error      string `json:"error"`
	Size       int64  `json:"size"`
	Downloaded int64  `json:"downloaded"`
	Speed      int64  `json:"speed"`
}
