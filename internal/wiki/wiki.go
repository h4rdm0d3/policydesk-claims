// Package wiki reads the brokers' wikis from a directory: every .md file,
// by its path. An ingest.Source.
package wiki

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/h4rdm0d3/policydesk-claims/internal/ingest"
)

// Dir is a wiki on disk.
type Dir string

// Docs is every document under the directory.
func (d Dir) Docs(ctx context.Context) ([]ingest.Doc, error) {
	var docs []ingest.Doc
	err := filepath.WalkDir(string(d), func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(string(d), p)
		docs = append(docs, ingest.Doc{Path: filepath.ToSlash(rel), Text: string(raw)})
		return ctx.Err()
	})
	return docs, err
}
