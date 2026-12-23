package ingest

import (
	"context"
	"strings"
	"testing"
)

type docs []Doc

func (d docs) Docs(context.Context) ([]Doc, error) { return d, nil }

type lengthEmbedder struct{ calls int }

func (e *lengthEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	e.calls++
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = []float32{float32(len(t))}
	}
	return out, nil
}

type keep struct{ chunks []Chunk }

func (k *keep) Replace(_ context.Context, c []Chunk) error { k.chunks = c; return nil }

func TestRun(t *testing.T) {
	e, s := &lengthEmbedder{}, &keep{}
	n, err := Ingester{
		Source:   docs{{Path: "a.md", Text: strings.Repeat("x", 25)}, {Path: "b.md", Text: "short"}},
		Embedder: e, Store: s, Size: 10, Batch: 2,
	}.Run(context.Background())
	if err != nil || n != 4 || len(s.chunks) != 4 {
		t.Fatalf("stored %d chunks (%d), %v; want 4", n, len(s.chunks), err)
	}
	if e.calls != 2 {
		t.Errorf("embedded in %d calls, want 2 (batches of 2)", e.calls)
	}
	if s.chunks[2].Source != "a.md" || s.chunks[2].Embedding[0] != 5 || s.chunks[3].Source != "b.md" {
		t.Errorf("chunks: %+v", s.chunks)
	}
}

func TestSplit(t *testing.T) {
	if got := Split("€€€€€", 2); len(got) != 3 || got[2] != "€" {
		t.Errorf("Split counts characters, not bytes: %q", got)
	}
}
