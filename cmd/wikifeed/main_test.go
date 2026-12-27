package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A feed of two documents, a and b, at 60 s and 120 s, each in two
// variants.
func feed(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"schedule.json": `[{"id":"a","path":"b1/pages/a.md","publish_at":60,"variants":["v1.md","v2.md"]},
		                   {"id":"b","path":"b1/pages/b.md","publish_at":120,"variants":["v1.md","v2.md"]}]`,
		"a__v1.md": "a, first", "a__v2.md": "a, second",
		"b__v1.md": "b, first", "b__v2.md": "b, second",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func get(t *testing.T, h http.Handler, target string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec.Code, rec.Body.String()
}

type changes struct {
	Changes []change `json:"changes"`
	Cursor  int      `json:"cursor"`
}

func TestPublishesOnSchedule(t *testing.T) {
	start := time.Unix(1_800_000_000, 0)
	docs, err := load(feed(t), "v1.md", start)
	if err != nil {
		t.Fatal(err)
	}
	now := start
	h := handler(docs, func() time.Time { return now })
	list := func(target string) changes {
		code, body := get(t, h, target)
		var c changes
		if code != http.StatusOK || json.Unmarshal([]byte(body), &c) != nil {
			t.Fatalf("%s: %d %s", target, code, body)
		}
		return c
	}
	if c := list("/changes"); len(c.Changes) != 0 || c.Cursor != 0 {
		t.Errorf("before anything's published: %+v", c)
	}
	if code, _ := get(t, h, "/docs/b1/pages/a.md"); code != http.StatusNotFound {
		t.Errorf("a document before it's published: %d", code)
	}
	now = start.Add(90 * time.Second)
	c := list("/changes")
	if len(c.Changes) != 1 || c.Changes[0].Path != "b1/pages/a.md" || !c.Changes[0].PublishedAt.Equal(start.Add(time.Minute)) || c.Cursor != 1 {
		t.Errorf("after a: %+v", c)
	}
	if code, body := get(t, h, "/docs/b1/pages/a.md"); code != http.StatusOK || body != "a, first" {
		t.Errorf("a: %d %q", code, body)
	}
	now = start.Add(5 * time.Minute)
	if c := list("/changes?since=1"); len(c.Changes) != 1 || c.Changes[0].Path != "b1/pages/b.md" || c.Cursor != 2 {
		t.Errorf("since 1: %+v", c)
	}
	if c := list("/changes?since=2"); len(c.Changes) != 0 || c.Cursor != 2 {
		t.Errorf("nothing new: %+v", c)
	}
	if code, _ := get(t, h, "/changes?since=x"); code != http.StatusBadRequest {
		t.Errorf("a bad cursor: %d", code)
	}
}

// A seed picks the same variants every time, not always the first.
func TestSeededVariants(t *testing.T) {
	dir, start := feed(t), time.Unix(0, 0)
	seen := map[string]bool{}
	for seed := range 20 {
		docs, err := load(dir, string(rune('0'+seed%10))+"0", start)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := load(dir, string(rune('0'+seed%10))+"0", start)
		if docs[0].Text != again[0].Text || docs[1].Text != again[1].Text {
			t.Fatal("one seed picked different variants")
		}
		seen[docs[0].Text] = true
	}
	if len(seen) != 2 {
		t.Errorf("seeds picked only %v", seen)
	}
}

func TestBadSchedule(t *testing.T) {
	dir := feed(t)
	os.WriteFile(filepath.Join(dir, "schedule.json"), []byte(`[{"id":"a","path":"p","publish_at":60,"variants":["v1.md"]},{"id":"b","path":"q","publish_at":60,"variants":["v1.md"]}]`), 0o600)
	if _, err := load(dir, "v1.md", time.Unix(0, 0)); err == nil {
		t.Error("two documents at the same time loaded")
	}
}
