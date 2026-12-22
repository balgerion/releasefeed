package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

var day = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func numbered(from, to int) []Release {
	var releases []Release
	for i := to; i >= from; i-- {
		releases = append(releases, Release{ID: fmt.Sprint(i), FeedName: "qui", Title: fmt.Sprintf("v1.%d.0", i), Content: "notes", PublishedAt: day.AddDate(0, 0, i)})
	}
	return releases
}

func add(t *testing.T, h *History, f Feed, releases []Release) {
	t.Helper()
	if err := h.Add(f, releases); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryKeepsReleasesTheFeedDropped(t *testing.T) {
	dir := t.TempDir()
	f := Feed{Name: "qui", History: 4}
	add(t, NewHistory(dir), f, numbered(1, 3))
	edited := numbered(3, 5)
	edited[2].Content = "edited notes"
	add(t, NewHistory(dir), f, edited)
	got := NewHistory(dir).Releases("qui")
	if titles(got) != "v1.5.0, v1.4.0, v1.3.0, v1.2.0" {
		t.Fatalf("got %s", titles(got))
	}
	if got[2].Content != "edited notes" {
		t.Errorf("the listed version of a release must win, got %q", got[2].Content)
	}
	f.History = 2
	add(t, NewHistory(dir), f, edited)
	if got := titles(NewHistory(dir).Releases("qui")); got != "v1.5.0, v1.4.0" {
		t.Errorf("a lower limit must drop the oldest, got %s", got)
	}
}

func TestHistoryFollowsIgnoreTitles(t *testing.T) {
	h := NewHistory(t.TempDir())
	f := Feed{Name: "qui", History: 10}
	add(t, h, f, numbered(1, 3))
	f.ignoreTitles = []*regexp.Regexp{regexp.MustCompile(`^v1\.2\.`)}
	add(t, h, f, numbered(3, 3))
	if got := titles(h.Releases("qui")); got != "v1.3.0, v1.1.0" {
		t.Errorf("got %s", got)
	}
}

func TestHistoryFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	h := NewHistory(dir)
	f := Feed{Name: "a/b", History: 10}
	off := Feed{Name: "a/b"}
	add(t, h, off, numbered(1, 2))
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("without history nothing may be written")
	}
	add(t, h, f, numbered(1, 2))
	path := filepath.Join(dir, "a%2Fb.json.gz")
	if err := os.Chtimes(path, day, day); err != nil {
		t.Fatal(err)
	}
	add(t, h, f, numbered(1, 2))
	if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(day) {
		t.Errorf("an unchanged feed must not be written again: %v %v", info, err)
	}
	if err := os.WriteFile(path, []byte("broken"), 0644); err != nil {
		t.Fatal(err)
	}
	add(t, h, f, numbered(2, 3))
	if got := titles(h.Releases("a/b")); got != "v1.3.0, v1.2.0" {
		t.Errorf("a broken file must be replaced, got %s", got)
	}
	add(t, h, off, numbered(2, 3))
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("switching history off must remove the file, left %v", files)
	}
}

func TestHistoryConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	for config, want := range map[string]string{
		"defaults: {history: 30}\nfeeds: [{name: a}, {name: b, history: 50}, {name: c, history: 5}]": "30 50 5",
		"feeds: [{name: a}, {name: b, history: 50}, {name: c}]":                                      "0 50 0",
	} {
		if err := os.WriteFile(path, []byte(config), 0644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadConfig(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(cfg.Feeds[0].History, " ", cfg.Feeds[1].History, " ", cfg.Feeds[2].History); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}
