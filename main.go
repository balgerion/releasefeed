package main

import (
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"releasefeed/internal"
)

func main() {
	cfg, err := internal.LoadConfig("config/config.yaml")
	if err != nil {
		log.Fatal(err)
	}

	st, err := internal.NewState("config/state.json", "config/alerted.json", "config/release-lines.json")
	if err != nil {
		log.Fatal(err)
	}

	cache := internal.NewCache()
	history := internal.NewHistory("config/history")
	app := internal.NewApprise(cfg.Apprise.URL)
	status := internal.NewStatusBoard()

	http.Handle("/image/", http.StripPrefix("/image/", http.FileServer(http.Dir("config/image"))))
	http.HandleFunc("/feed", internal.FeedHandler(cache, cfg.Server.BaseURL))
	http.HandleFunc("/release/{name}/{title}", internal.ReleaseHandler(cache))
	http.HandleFunc("/api/releases", internal.ReleasesHandler(cache, history))
	http.HandleFunc("/status", internal.StatusHandler(status))
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	go func() {
		log.Printf("listening on :%s", cfg.Server.Port)
		if err := http.ListenAndServe(":"+cfg.Server.Port, nil); err != nil {
			log.Fatal(err)
		}
	}()

	for _, f := range cfg.Feeds {
		interval, err := time.ParseDuration(f.FetchInterval)
		if err != nil {
			log.Fatalf("invalid interval for feed %s: %v", f.Name, err)
		}

		poll := func() {
			log.Printf("[%s] fetching", f.Name)
			releases, err := internal.Fetch(f.Name, f.URL)
			if err != nil {
				log.Printf("[%s] fetch error: %v", f.Name, err)
				if status.Failure(f.Name, err) == 5 {
					fail := internal.Release{FeedName: f.Name, Title: "feed failing: " + err.Error(), URL: f.URL}
					if err := app.Notify(fail, f.AppriseTags, nil); err != nil {
						log.Printf("[%s] apprise error: %v", f.Name, err)
					}
				}
				return
			}
			log.Printf("[%s] got %d releases", f.Name, len(releases))
			quiet := !st.Known(f.Name)
			seen := make(map[string]time.Time, len(releases))
			alerted := make(map[string]bool, len(releases))
			normalized := make([]internal.Release, 0, len(releases))
			current, lines := f.Filter(releases, st.Lines(f.Name))
			if lines != nil {
				if err := st.SetLines(f.Name, lines); err != nil {
					log.Printf("state error: %v", err)
				}
			}
			for _, r := range current {
				r = internal.Normalize(r, f)
				r.Image = f.Image
				t, known := st.FirstSeen(f.Name, r.ID)
				if known {
					r.PublishedAt = t
				} else {
					log.Printf("[%s] new release: %s", f.Name, r.Title)
				}
				done := quiet || st.Alerted(f.Name, r.ID)
				if !done {
					matched := internal.MatchedKeywords(r.Title+" "+r.Content, f.AlertKeywords)
					if len(matched) > 0 || (f.NotifyAll && !known) {
						log.Printf("[%s] alert: %s (keywords: %s)", f.Name, r.Title, strings.Join(matched, ", "))
						if err := app.Notify(r, f.AppriseTags, matched); err != nil {
							log.Printf("[%s] apprise error: %v", f.Name, err)
							if known {
								seen[r.ID] = r.PublishedAt
							}
							normalized = append(normalized, r)
							continue
						}
						done = true
					}
				}
				seen[r.ID] = r.PublishedAt
				alerted[r.ID] = done
				normalized = append(normalized, r)
			}
			if err := st.Replace(f.Name, seen, alerted); err != nil {
				log.Printf("state error: %v", err)
			}
			sort.Slice(normalized, func(i, j int) bool {
				return normalized[i].PublishedAt.After(normalized[j].PublishedAt)
			})
			if err := history.Add(f, normalized); err != nil {
				log.Printf("[%s] history error: %v", f.Name, err)
			}
			if len(normalized) > f.MaxEntries {
				normalized = normalized[:f.MaxEntries]
			}
			cache.Set(f.Name, normalized)
			status.Success(f.Name, len(normalized))
		}

		poll()

		go func() {
			t := time.NewTicker(interval)
			defer t.Stop()
			for range t.C {
				poll()
			}
		}()
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
}
