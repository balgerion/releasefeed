package internal

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

type History struct {
	mu  sync.Mutex
	dir string
}

func NewHistory(dir string) *History {
	return &History{dir: dir}
}

func (h *History) path(feed string) string {
	return filepath.Join(h.dir, url.PathEscape(feed)+".json.gz")
}

func (h *History) read(feed string) ([]Release, []byte, error) {
	f, err := os.Open(h.path(feed))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, err
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		return nil, nil, err
	}
	var releases []Release
	if err := json.Unmarshal(data, &releases); err != nil {
		return nil, nil, err
	}
	return releases, data, nil
}

func (h *History) Releases(feed string) []Release {
	h.mu.Lock()
	defer h.mu.Unlock()
	releases, _, err := h.read(feed)
	if err != nil {
		log.Printf("[%s] history: cannot read: %v", feed, err)
	}
	return releases
}

func (h *History) Add(f Feed, current []Release) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if f.History <= 0 {
		err := os.Remove(h.path(f.Name))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	stored, old, err := h.read(f.Name)
	if err != nil {
		log.Printf("[%s] history: cannot read, starting fresh: %v", f.Name, err)
	}
	merged := make([]Release, 0, len(current)+len(stored))
	listed := make(map[string]bool, len(current))
	for _, r := range current {
		listed[r.ID] = true
		merged = append(merged, r)
	}
	for _, r := range stored {
		if !listed[r.ID] && !f.IgnoreTitle(r.Title) {
			merged = append(merged, r)
		}
	}
	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].PublishedAt.After(merged[j].PublishedAt)
	})
	if len(merged) > f.History {
		merged = merged[:f.History]
	}
	data, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	if bytes.Equal(data, old) {
		return nil
	}
	return h.write(f.Name, data)
}

func (h *History) write(feed string, data []byte) error {
	if err := os.MkdirAll(h.dir, 0755); err != nil {
		return err
	}
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	if _, err := zw.Write(data); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	tmp := h.path(feed) + ".tmp"
	if err := os.WriteFile(tmp, b.Bytes(), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, h.path(feed))
}
