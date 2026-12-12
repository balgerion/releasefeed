package internal

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func releasesAt(entries ...string) []Release {
	out := make([]Release, 0, len(entries))
	for _, e := range entries {
		day, title, _ := strings.Cut(e, " ")
		at, err := time.Parse("2006-01-02T15:04", day)
		if err != nil {
			panic(err)
		}
		out = append(out, Release{ID: title, Title: title, PublishedAt: at})
	}
	return out
}

func titles(releases []Release) string {
	out := make([]string, 0, len(releases))
	for _, r := range releases {
		out = append(out, r.Title)
	}
	return strings.Join(out, ", ")
}

func TestFilterIgnoresBackports(t *testing.T) {
	prerelease := regexp.MustCompile(`(?i)[0-9][-._+]?rc`)
	cases := []struct {
		name string
		in   []Release
		want string
	}{
		{
			"argo cd: patches to 3.4 and 3.5 after 3.6 is out",
			releasesAt(
				"2026-11-24T18:20 v3.6.3",
				"2026-11-24T18:20 v3.5.9",
				"2026-11-24T17:20 v3.4.15",
				"2026-11-18T10:00 v3.6.2",
				"2026-11-18T10:00 v3.5.8",
				"2026-11-18T09:00 v3.4.14",
				"2026-11-10T10:00 v3.6.1",
			),
			"v3.6.3, v3.6.2, v3.6.1",
		},
		{
			"k3s: three older lines released with the newest one",
			releasesAt(
				"2026-11-04T10:03 v1.37.2+k3s1",
				"2026-11-04T10:02 v1.36.6+k3s1",
				"2026-11-04T10:01 v1.35.10+k3s1",
				"2026-11-04T10:00 v1.34.13+k3s1",
				"2026-10-14T10:00 v1.37.1+k3s1",
			),
			"v1.37.2+k3s1, v1.37.1+k3s1",
		},
		{
			"valkey: older major lines",
			releasesAt(
				"2026-11-19T09:00 9.2.0",
				"2026-11-18T09:00 9.0.8",
				"2026-11-18T09:00 8.1.12",
				"2026-11-18T09:00 7.2.16",
				"2026-10-30T09:00 9.1.0",
			),
			"9.2.0, 9.1.0",
		},
		{
			"history stays: each line was the newest when it came out",
			releasesAt(
				"2026-11-20T10:00 v2.4.0",
				"2026-11-12T10:00 v2.3.0",
				"2026-09-25T10:00 v2.2.0",
			),
			"v2.4.0, v2.3.0, v2.2.0",
		},
		{
			"a prerelease of the next line does not make the stable line a backport",
			releasesAt(
				"2026-11-24T18:20 v3.6.3",
				"2026-11-20T10:00 v3.7.0-rc1",
				"2026-11-18T10:00 v3.6.2",
			),
			"v3.6.3, v3.6.2",
		},
		{
			"products of one feed are compared apart",
			releasesAt(
				"2026-11-23T15:21 UniFi InnerSpace MCP v0.1.0",
				"2026-11-20T20:36 unifi-mcp-shared v0.6.45",
				"2026-11-15T10:00 UniFi Network MCP v0.9.0",
			),
			"UniFi InnerSpace MCP v0.1.0, unifi-mcp-shared v0.6.45, UniFi Network MCP v0.9.0",
		},
		{
			"titles without a version stay",
			releasesAt(
				"2026-11-20T10:00 Winter release",
				"2026-11-10T10:00 v2.0.0",
			),
			"Winter release, v2.0.0",
		},
	}
	for _, c := range cases {
		f := Feed{IgnoreBackports: true, ignoreTitles: []*regexp.Regexp{prerelease}}
		kept, _ := f.Filter(c.in, nil)
		if got := titles(kept); got != c.want {
			t.Errorf("%s:\n got: %s\nwant: %s", c.name, got, c.want)
		}
	}
}

func TestFilterRemembersLinesThatLeftTheFeed(t *testing.T) {
	prerelease := regexp.MustCompile(`(?i)[0-9][-._+]?rc`)
	cases := []struct {
		name  string
		polls [][]Release
		want  string
	}{
		{
			"k3s: release candidates push out v1.37.2, which hid v1.36.7 and v1.35.11",
			[][]Release{
				releasesAt(
					"2026-12-02T20:32 v1.37.3+k3s1",
					"2026-12-02T20:29 v1.36.7+k3s1",
					"2026-12-02T20:28 v1.35.11+k3s1",
					"2026-11-03T17:32 v1.37.2+k3s1",
				),
				releasesAt(
					"2026-12-09T16:50 v1.37.4-rc1+k3s1",
					"2026-12-02T20:32 v1.37.3+k3s1",
					"2026-12-02T20:29 v1.36.7+k3s1",
					"2026-12-02T20:28 v1.35.11+k3s1",
				),
			},
			"v1.37.3+k3s1",
		},
		{
			"k3s: the older line comes minutes before the newest, with only release candidates left",
			[][]Release{
				releasesAt("2026-12-02T20:32 v1.37.3+k3s1"),
				releasesAt(
					"2026-12-14T20:28 v1.35.12+k3s1",
					"2026-12-11T12:58 v1.37.4-rc3+k3s1",
				),
			},
			"",
		},
		{
			"cloudnative-pg: v1.29.1, which hid v1.28.4, leaves the feed",
			[][]Release{
				releasesAt(
					"2026-11-17T11:31 v1.30.2",
					"2026-06-29T16:36 v1.30.0",
					"2026-06-29T16:06 v1.29.2",
					"2026-06-29T15:38 v1.28.4",
					"2026-05-08T14:33 v1.29.1",
				),
				releasesAt(
					"2026-12-10T10:45 v1.30.3",
					"2026-11-17T11:31 v1.30.2",
					"2026-06-29T16:36 v1.30.0",
					"2026-06-29T16:06 v1.29.2",
					"2026-06-29T15:38 v1.28.4",
				),
			},
			"v1.30.3, v1.30.2, v1.30.0, v1.29.2",
		},
		{
			"an edit that moves the date of a line forward does not free its backports",
			[][]Release{
				releasesAt("2026-12-02T20:32 v1.37.3"),
				releasesAt("2026-12-05T10:00 v1.37.3", "2026-12-04T10:00 v1.36.7"),
			},
			"v1.37.3",
		},
	}
	for _, c := range cases {
		dir := t.TempDir()
		f := Feed{Name: "feed", IgnoreBackports: true, ignoreTitles: []*regexp.Regexp{prerelease}}
		got := ""
		for _, poll := range c.polls {
			st, err := NewState(filepath.Join(dir, "state.json"), filepath.Join(dir, "alerted.json"), filepath.Join(dir, "release-lines.json"))
			if err != nil {
				t.Fatal(err)
			}
			kept, lines := f.Filter(poll, st.Lines(f.Name))
			if err := st.SetLines(f.Name, lines); err != nil {
				t.Fatal(err)
			}
			got = titles(kept)
		}
		if got != c.want {
			t.Errorf("%s:\n got: %s\nwant: %s", c.name, got, c.want)
		}
	}
}

func TestFilterKeepsBackportsByDefault(t *testing.T) {
	in := releasesAt(
		"2026-11-24T18:20 v3.6.3",
		"2026-11-24T18:20 v3.5.9",
		"2026-11-18T10:00 v3.6.2",
	)
	kept, lines := Feed{}.Filter(in, nil)
	if got := titles(kept); got != "v3.6.3, v3.5.9, v3.6.2" || lines != nil {
		t.Errorf("got: %s, lines: %v", got, lines)
	}
}
