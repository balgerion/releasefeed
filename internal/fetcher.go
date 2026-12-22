package internal

import (
	"net/http"
	"time"

	"github.com/mmcdole/gofeed/v2"
)

var client = &http.Client{Timeout: 30 * time.Second}

type Release struct {
	ID          string
	FeedName    string
	Title       string
	Content     string
	URL         string
	PublishedAt time.Time
    Image       string
}

func Fetch(feedName, url string) ([]Release, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	f, err := gofeed.ParseResponse(resp)
	if err != nil {
		return nil, err
	}
	releases := make([]Release, 0, len(f.Items))
	for _, item := range f.Items {
		r := Release{
			ID:       item.ID,
			FeedName: feedName,
			Title:    item.Title,
			URL:      item.Link,
		}
		if r.ID == "" {
			r.ID = item.Link
		}
		if item.Content != "" {
			r.Content = item.Content
		} else {
			r.Content = item.Description
		}
		r.PublishedAt = item.Published
		if r.PublishedAt.IsZero() {
			r.PublishedAt = item.Updated
		}
		releases = append(releases, r)
	}
	return releases, nil
}
