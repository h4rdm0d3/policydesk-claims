// wikifeed is the brokers' wiki change feed, as the lab runs it: the
// documents brokers publish while claims arrive. Read-only.
//
//	wikifeed -dir DIR [-addr :8082]
//
//	GET /changes?since=N   200: the documents published after the first N,
//	                       oldest first, and the cursor to ask from next
//	GET /docs/{path}       200 with a published document's text, 404 for
//	                       any other path
//	GET /healthz           200
//
// DIR holds schedule.json, [{"id", "path", "publish_at", "variants"}]
// in publication order (publish_at: seconds into the run), and each
// variant as <id>__<variant> (the lab mounts them as a ConfigMap). Which
// variant of each document is published, and when the run started, come
// from the environment, set when a run starts:
//
//	FEED_START    the run's start, in Unix seconds; unset or 0: nothing
//	              is published
//	FEED_VARIANT  a variant's name (v1.md) to publish of every document,
//	              or a number: a seed that picks one of each at random
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"hash/fnv"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// scheduled is one document as schedule.json lists it.
type scheduled struct {
	ID        string   `json:"id"`
	Path      string   `json:"path"`
	PublishAt int      `json:"publish_at"`
	Variants  []string `json:"variants"`
}

// doc is a document the feed publishes: where, when, and its text.
type doc struct {
	Path string
	At   time.Time
	Text string
}

// load reads dir's schedule and, of each document, the variant variant
// names (or the one a seed picks), published start plus its publish_at.
func load(dir, variant string, start time.Time) ([]doc, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "schedule.json"))
	if err != nil {
		return nil, err
	}
	var sched []scheduled
	if err := json.Unmarshal(raw, &sched); err != nil {
		return nil, fmt.Errorf("schedule.json: %w", err)
	}
	seed, err := strconv.ParseUint(variant, 10, 64)
	seeded := err == nil
	var docs []doc
	last := -1
	for _, s := range sched {
		if len(s.Variants) == 0 {
			return nil, fmt.Errorf("%s has no variants", s.ID)
		}
		if s.PublishAt <= last {
			return nil, fmt.Errorf("%s: publish_at %d isn't after the one before", s.ID, s.PublishAt)
		}
		last = s.PublishAt
		name := variant
		if seeded {
			h := fnv.New64a()
			fmt.Fprintf(h, "%d/%s", seed, s.ID)
			name = s.Variants[h.Sum64()%uint64(len(s.Variants))]
		}
		text, err := os.ReadFile(filepath.Join(dir, s.ID+"__"+name))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.ID, err)
		}
		docs = append(docs, doc{Path: s.Path, At: start.Add(time.Duration(s.PublishAt) * time.Second), Text: string(text)})
	}
	return docs, nil
}

// change is one entry of GET /changes.
type change struct {
	Path        string    `json:"path"`
	PublishedAt time.Time `json:"published_at"`
}

// handler serves docs, each from its time on, as now says.
func handler(docs []doc, now func() time.Time) http.Handler {
	published := func() int {
		n, t := 0, now()
		for n < len(docs) && !docs[n].At.After(t) {
			n++
		}
		return n
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /changes", func(w http.ResponseWriter, r *http.Request) {
		since := 0
		if s := r.URL.Query().Get("since"); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 {
				http.Error(w, "since: want a cursor this feed gave", http.StatusBadRequest)
				return
			}
			since = n
		}
		n := published()
		out := struct {
			Changes []change `json:"changes"`
			Cursor  int      `json:"cursor"`
		}{Changes: []change{}, Cursor: n}
		for _, d := range docs[min(since, n):n] {
			out.Changes = append(out.Changes, change{Path: d.Path, PublishedAt: d.At.UTC()})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("GET /docs/{path...}", func(w http.ResponseWriter, r *http.Request) {
		path := r.PathValue("path")
		for _, d := range docs[:published()] {
			if d.Path == path {
				w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
				w.Write([]byte(d.Text))
				return
			}
		}
		http.Error(w, "no such document", http.StatusNotFound)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}

func main() {
	addr := flag.String("addr", ":8082", "where to listen")
	dir := flag.String("dir", "", "the schedule and its documents")
	flag.Parse()
	var docs []doc
	if s := os.Getenv("FEED_START"); s != "" && s != "0" {
		sec, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			log.Fatalf("FEED_START: want Unix seconds, got %q", s)
		}
		variant := os.Getenv("FEED_VARIANT")
		if variant == "" {
			log.Fatal(errors.New("FEED_VARIANT: want a variant's name or a seed"))
		}
		if docs, err = load(*dir, variant, time.Unix(sec, 0)); err != nil {
			log.Fatalf("loading the feed: %v", err)
		}
	}
	log.Printf("wiki feed on %s: %d documents", *addr, len(docs))
	log.Fatal(http.ListenAndServe(*addr, handler(docs, time.Now)))
}
