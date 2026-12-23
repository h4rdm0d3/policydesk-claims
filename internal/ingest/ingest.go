// Package ingest puts the wiki into the vector store: each document cut
// into chunks, each chunk embedded.
package ingest

import (
	"context"
	"fmt"
)

// Doc is one wiki document.
type Doc struct {
	Path string
	Text string
}

// Source lists the wiki's documents.
type Source interface {
	Docs(ctx context.Context) ([]Doc, error)
}

// Embedder turns texts into vectors, one each, in order.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// Chunk is a piece of a document, with its embedding.
type Chunk struct {
	Source    string
	Text      string
	Embedding []float32
}

// Store keeps the chunks.
type Store interface {
	// Replace swaps every chunk for these.
	Replace(ctx context.Context, chunks []Chunk) error
}

// Ingester reads, cuts, embeds and stores the wiki.
type Ingester struct {
	Source   Source
	Embedder Embedder
	Store    Store
	// Size is a chunk's length, in characters; Batch is how many chunks go
	// to the embedder at once.
	Size, Batch int
}

// Run ingests the whole wiki once, and says how many chunks it stored.
func (in Ingester) Run(ctx context.Context) (int, error) {
	docs, err := in.Source.Docs(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing documents: %w", err)
	}
	var chunks []Chunk
	for _, d := range docs {
		for _, text := range Split(d.Text, in.Size) {
			chunks = append(chunks, Chunk{Source: d.Path, Text: text})
		}
	}
	for i := 0; i < len(chunks); i += in.Batch {
		batch := chunks[i:min(i+in.Batch, len(chunks))]
		texts := make([]string, len(batch))
		for j, c := range batch {
			texts[j] = c.Text
		}
		vecs, err := in.Embedder.Embed(ctx, texts)
		if err != nil {
			return 0, fmt.Errorf("embedding chunks: %w", err)
		}
		if len(vecs) != len(batch) {
			return 0, fmt.Errorf("embedding chunks: %d vectors for %d chunks", len(vecs), len(batch))
		}
		for j := range batch {
			batch[j].Embedding = vecs[j]
		}
	}
	return len(chunks), in.Store.Replace(ctx, chunks)
}

// Split cuts text into pieces of size characters, the last one shorter.
func Split(text string, size int) []string {
	runes := []rune(text)
	var out []string
	for i := 0; i < len(runes); i += size {
		out = append(out, string(runes[i:min(i+size, len(runes))]))
	}
	return out
}
