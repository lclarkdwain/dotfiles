package update

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"sort"
	"time"
)

const NewsFeed = "https://archlinux.org/feeds/news/"

// NewsItem is one Arch news post.
type NewsItem struct {
	Title     string    `json:"title"`
	Link      string    `json:"link"`
	Published time.Time `json:"published"`
}

// ParseNews reads the RSS feed, newest first.
func ParseNews(data []byte) ([]NewsItem, error) {
	var feed struct {
		Items []struct {
			Title   string `xml:"title"`
			Link    string `xml:"link"`
			PubDate string `xml:"pubDate"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, fmt.Errorf("arch news: %w", err)
	}
	var out []NewsItem
	for _, it := range feed.Items {
		t, err := time.Parse(time.RFC1123Z, it.PubDate)
		if err != nil {
			return nil, fmt.Errorf("arch news: %q: %w", it.Title, err)
		}
		out = append(out, NewsItem{Title: it.Title, Link: it.Link, Published: t})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Published.After(out[j].Published) })
	return out, nil
}

// FetchNews gets the feed; a variable so tests never reach the network.
var FetchNews = func(ctx context.Context) ([]NewsItem, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, NewsFeed, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", NewsFeed, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return ParseNews(data)
}

// NewsState is $XDG_STATE_HOME/overdrive/news.json: news up to Acked has been read.
type NewsState struct {
	Acked time.Time `json:"acknowledged_through"`
}

// FirstRunWindow is how far back a machine with no news state counts posts as unread: the
// feed reaches back years, and only recent posts can concern the next upgrade.
const FirstRunWindow = 30 * 24 * time.Hour

func LoadNews(path string, now time.Time) (NewsState, error) {
	var s NewsState
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return NewsState{Acked: now.Add(-FirstRunWindow)}, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

func SaveNews(path string, s NewsState) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeJSON(path, append(b, '\n'))
}

// Unread lists the posts newer than the acknowledged mark.
func Unread(items []NewsItem, s NewsState) []NewsItem {
	var out []NewsItem
	for _, it := range items {
		if it.Published.After(s.Acked) {
			out = append(out, it)
		}
	}
	return out
}

// Ack moves the mark to the newest of items.
func Ack(s NewsState, items []NewsItem) NewsState {
	for _, it := range items {
		if it.Published.After(s.Acked) {
			s.Acked = it.Published
		}
	}
	return s
}
