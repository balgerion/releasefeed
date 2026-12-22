package internal

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const atomFeed = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Release notes from demo</title>
  <entry>
    <id>tag:github.com,2008:Repository/1/v1.2.0</id>
    <updated>2026-12-13T21:59:03Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/a/demo/releases/tag/v1.2.0"/>
    <title>v1.2.0</title>
    <content type="html">&lt;h2&gt;Fixes&lt;/h2&gt;&lt;p&gt;bug&lt;/p&gt;</content>
  </entry>
</feed>`

const rssFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>demo</title>
  <item>
    <title>v2.0.0</title>
    <link>https://gitea.com/a/demo/releases/tag/v2.0.0</link>
    <description>notes</description>
    <pubDate>Sun, 13 Dec 2026 21:59:03 +0000</pubDate>
  </item>
</channel></rss>`

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/atom":
			w.Write([]byte(atomFeed))
		case "/rss":
			w.Write([]byte(rssFeed))
		case "/html":
			w.Write([]byte("<html><body>maintenance</body></html>"))
		default:
			http.Error(w, atomFeed, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	at := time.Date(2026, 12, 13, 21, 59, 3, 0, time.UTC)
	cases := []struct {
		path string
		want Release
	}{
		{"/atom", Release{ID: "tag:github.com,2008:Repository/1/v1.2.0", Title: "v1.2.0", Content: "<h2>Fixes</h2><p>bug</p>", URL: "https://github.com/a/demo/releases/tag/v1.2.0"}},
		{"/rss", Release{ID: "https://gitea.com/a/demo/releases/tag/v2.0.0", Title: "v2.0.0", Content: "notes", URL: "https://gitea.com/a/demo/releases/tag/v2.0.0"}},
	}
	for _, c := range cases {
		got, err := Fetch("Demo", srv.URL+c.path)
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: %d releases, error %v", c.path, len(got), err)
		}
		if !got[0].PublishedAt.Equal(at) {
			t.Errorf("%s: published %v", c.path, got[0].PublishedAt)
		}
		c.want.FeedName, c.want.PublishedAt = "Demo", got[0].PublishedAt
		if got[0] != c.want {
			t.Errorf("%s: got %+v", c.path, got[0])
		}
	}

	for _, path := range []string{"/missing", "/html"} {
		if got, err := Fetch("Demo", srv.URL+path); err == nil {
			t.Errorf("%s: no error, %d releases", path, len(got))
		}
	}
	if _, err := Fetch("Demo", srv.URL+"/missing"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("a 404 must be named in the error: %v", err)
	}
}
