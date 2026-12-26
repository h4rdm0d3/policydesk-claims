// Package wiki reads the brokers' wikis from a directory: every .md file,
// by its path. An ingest.Source.
//
// In a lab the wikis come as ConfigMaps, one per broker, mounted together
// at one directory. A ConfigMap's keys can't hold "/", so a file's path is
// written with "__" between its parts (harbour-mutual__policies__home__v4.md
// is harbour-mutual/policies/home/v4.md). A wiki laid out in folders on
// disk reads the same.
package wiki

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/h4rdm0d3/policydesk-claims/internal/ingest"
)

// Separator stands for "/" in a file name that holds a whole path.
const Separator = "__"

// Dir is a wiki on disk.
type Dir string

// Docs is every document under the directory. Folders starting with ".."
// are skipped: Kubernetes keeps a mounted ConfigMap's files there and links
// them into the directory, so each would otherwise be read twice.
func (d Dir) Docs(ctx context.Context) ([]ingest.Doc, error) {
	var docs []ingest.Doc
	err := filepath.WalkDir(string(d), func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if p != string(d) && strings.HasPrefix(e.Name(), "..") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".md") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(string(d), p)
		docs = append(docs, ingest.Doc{Path: Path(filepath.ToSlash(rel)), Text: string(raw)})
		return ctx.Err()
	})
	return docs, err
}

// Path is a file's path in the wiki, with Separator read as "/".
func Path(name string) string { return strings.ReplaceAll(name, Separator, "/") }
