// Package search is a decide.Retriever: embed the query, then find the
// nearest chunks in the vector store.
package search

import (
	"context"
	"fmt"

	"github.com/h4rdm0d3/policydesk-claims/internal/decide"
	"github.com/h4rdm0d3/policydesk-claims/internal/ingest"
)

// Index finds the chunks nearest a vector.
type Index interface {
	Nearest(ctx context.Context, vec []float32, k int) ([]decide.Passage, error)
}

// Retriever searches Index for a query's embedding.
type Retriever struct {
	Embedder ingest.Embedder
	Index    Index
}

// Retrieve is the k passages nearest query.
func (r Retriever) Retrieve(ctx context.Context, query string, k int) ([]decide.Passage, error) {
	vecs, err := r.Embedder.Embed(ctx, []string{query})
	if err != nil {
		return nil, fmt.Errorf("embedding the query: %w", err)
	}
	return r.Index.Nearest(ctx, vecs[0], k)
}
