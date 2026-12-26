package wiki

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A wiki mounted as ConfigMaps: flat files whose names hold their paths,
// linked from Kubernetes' ..data folder. Each is read once, by its path;
// files in folders read the same; anything but .md is left out.
func TestDocs(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "..2026_12_26_15_00_00.000000001")
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(data, "harbour-mutual__policies__home__v4.md"), "home v4")
	write(filepath.Join(data, "fern-assurance__index.md"), "fern")
	if err := os.Symlink(filepath.Base(data), filepath.Join(dir, "..data")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"harbour-mutual__policies__home__v4.md", "fern-assurance__index.md"} {
		if err := os.Symlink(filepath.Join("..data", name), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "summit-shield", "sops", "claims.md"), "sop")
	write(filepath.Join(dir, "brokers.yaml"), "not a doc")

	docs, err := Dir(dir).Docs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range docs {
		got = append(got, d.Path+"="+d.Text)
	}
	slices.Sort(got)
	want := []string{"fern-assurance/index.md=fern", "harbour-mutual/policies/home/v4.md=home v4", "summit-shield/sops/claims.md=sop"}
	if !slices.Equal(got, want) {
		t.Errorf("docs = %v, want %v", got, want)
	}
}
