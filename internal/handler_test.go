package internal

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFeedEnclosure(t *testing.T) {
	cache := NewCache()
	cache.Set("Vaultwarden", []Release{{ID: "1", FeedName: "Vaultwarden", Title: "1.37.3", PublishedAt: time.Now(), Image: "https://icons.balgeriada.com/vaultwarden.webp"}})
	cache.Set("Hyprland", []Release{{ID: "2", FeedName: "Hyprland", Title: "v0.55.4", PublishedAt: time.Now(), Image: "hyprland.svg"}})
	cache.Set("Plain", []Release{{ID: "3", FeedName: "Plain", Title: "v1", PublishedAt: time.Now()}})
	rec := httptest.NewRecorder()
	FeedHandler(cache, "https://feed.example")(rec, httptest.NewRequest("GET", "/feed", nil))
	out := rec.Body.String()
	for _, want := range []string{
		`<link rel="enclosure" type="image/webp" href="https://icons.balgeriada.com/vaultwarden.webp"/>`,
		`<link rel="enclosure" type="image/svg+xml" href="https://feed.example/image/hyprland.svg"/>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
	if strings.Count(out, `rel="enclosure"`) != 2 {
		t.Errorf("release without image must not get an enclosure: %s", out)
	}
}

func TestReleasesFilter(t *testing.T) {
	cache := NewCache()
	cache.Set("Renovate", []Release{{FeedName: "Renovate", Title: "45.0.0", Content: "BREAKING CHANGES: node 24", PublishedAt: time.Now()}})
	cache.Set("Forgejo", []Release{{FeedName: "Forgejo", Title: "v13.0.1", Content: "bug fixes", PublishedAt: time.Now()}})
	for query, want := range map[string]int{"": 2, "?feed=renovate": 1, "?q=breaking": 1, "?feed=Forgejo&q=breaking": 0} {
		rec := httptest.NewRecorder()
		ReleasesHandler(cache, NewHistory(t.TempDir()))(rec, httptest.NewRequest("GET", "/api/releases"+query, nil))
		var got []apiRelease
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != want {
			t.Errorf("%q: got %d releases, want %d", query, len(got), want)
		}
	}
}

func TestReleasesHistory(t *testing.T) {
	cache, history := NewCache(), NewHistory(t.TempDir())
	add(t, history, Feed{Name: "qui", History: 30}, numbered(1, 5))
	cache.Set("qui", numbered(4, 5))
	add(t, history, Feed{Name: "Fluent Bit", History: 30}, numbered(1, 1))
	cache.Set("Fluent Bit", nil)
	for query, want := range map[string]string{
		"":                                     "v1.5.0 v1.4.0",
		"?feed=QUI":                            "v1.5.0 v1.4.0 v1.3.0 v1.2.0 v1.1.0",
		"?feed=qui&since=2026-12-03T12:00:00Z": "v1.5.0 v1.4.0 v1.3.0",
		"?feed=qui&since=2026-12-04T13:00:00%2B01:00": "v1.5.0 v1.4.0",
		"?since=2026-12-05T12:00:00Z":                 "v1.5.0",
		"?feed=fluent%20bit":                          "v1.1.0",
		"?feed=unknown":                               "",
	} {
		rec := httptest.NewRecorder()
		ReleasesHandler(cache, history)(rec, httptest.NewRequest("GET", "/api/releases"+query, nil))
		var list []apiRelease
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range list {
			got = append(got, r.Title)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: got %v, want %s", query, got, want)
		}
	}
	rec := httptest.NewRecorder()
	ReleasesHandler(cache, history)(rec, httptest.NewRequest("GET", "/api/releases?since=yesterday", nil))
	if rec.Code != 400 {
		t.Errorf("a wrong since must be refused, got %d", rec.Code)
	}
}
