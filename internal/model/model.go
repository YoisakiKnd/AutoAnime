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
}

// MikanOption identifies a series or a subtitle group and its public RSS feed.
type MikanOption struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

type MikanSearch struct {
	KeywordURL string        `json:"keyword_url"`
	Shows      []MikanOption `json:"shows"`
}

type Item struct {
	GUID  string `json:"guid"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

type Task struct {
	Hash           string `json:"hash"`
	Title          string `json:"title"`
	Status         string `json:"status"`
	Error          string `json:"error"`
	SubscriptionID int64  `json:"subscription_id"`
	Size           int64  `json:"size"`
	Downloaded     int64  `json:"downloaded"`
	Speed          int64  `json:"speed"`
}

type State struct {
	Subscriptions []Subscription `json:"subscriptions"`
	Tasks         []Task         `json:"tasks"`
}

type Progress struct {
	Status     string `json:"status"`
	Error      string `json:"error"`
	Size       int64  `json:"size"`
	Downloaded int64  `json:"downloaded"`
	Speed      int64  `json:"speed"`
}
