package internal

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var versionRe = regexp.MustCompile(`v?(\d+)\.(\d+)`)

type versionLine struct {
	product string
	major   int
	minor   int
}

func (a versionLine) olderThan(b versionLine) bool {
	return a.major < b.major || (a.major == b.major && a.minor < b.minor)
}

func parseLine(title string) (versionLine, bool) {
	m := versionRe.FindStringSubmatchIndex(title)
	if m == nil {
		return versionLine{}, false
	}
	major, err := strconv.Atoi(title[m[2]:m[3]])
	if err != nil {
		return versionLine{}, false
	}
	minor, err := strconv.Atoi(title[m[4]:m[5]])
	if err != nil {
		return versionLine{}, false
	}
	product := strings.ToLower(strings.TrimSpace(title[:m[0]]))
	return versionLine{product, major, minor}, true
}

type ReleaseLine struct {
	Product string    `json:"product"`
	Major   int       `json:"major"`
	Minor   int       `json:"minor"`
	Since   time.Time `json:"since"`
}

func (l ReleaseLine) version() versionLine {
	return versionLine{l.Product, l.Major, l.Minor}
}

func remember(known []ReleaseLine, releases []Release) []ReleaseLine {
	lines := append([]ReleaseLine{}, known...)
	for _, r := range releases {
		v, ok := parseLine(r.Title)
		if !ok {
			continue
		}
		i := slices.IndexFunc(lines, func(l ReleaseLine) bool { return l.version() == v })
		if i < 0 {
			lines = append(lines, ReleaseLine{v.product, v.major, v.minor, r.PublishedAt})
		} else if r.PublishedAt.Before(lines[i].Since) {
			lines[i].Since = r.PublishedAt
		}
	}
	return lines
}

func isBackport(r Release, lines []ReleaseLine) bool {
	v, ok := parseLine(r.Title)
	if !ok {
		return false
	}
	return slices.ContainsFunc(lines, func(l ReleaseLine) bool {
		return l.Product == v.product && v.olderThan(l.version()) && l.Since.Before(r.PublishedAt)
	})
}

func (f Feed) Filter(releases []Release, known []ReleaseLine) ([]Release, []ReleaseLine) {
	kept := make([]Release, 0, len(releases))
	for _, r := range releases {
		if !f.IgnoreTitle(r.Title) {
			kept = append(kept, r)
		}
	}
	if !f.IgnoreBackports {
		return kept, nil
	}
	lines := remember(known, kept)
	return slices.DeleteFunc(kept, func(r Release) bool { return isBackport(r, lines) }), lines
}
