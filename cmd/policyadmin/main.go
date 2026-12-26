// policyadmin is the brokers' policy administration system, as the lab
// runs it: who holds which policy, on which wording, from when to when,
// and its schedule. Read-only.
//
//	policyadmin [-data /data/policies.jsonl.gz] [-addr :8081]
//
//	GET /policies/{id}   200 with the policy, 404 if there's none
//	GET /healthz         200 once the policies are loaded
//
// The data is one policy per line, as GET answers it (docs/api.md),
// gzipped if its name ends in .gz. The image carries the brokers' policies
// (testdata/policies.jsonl.gz) at the default path.
package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
)

// maxLine is the longest policy line it reads.
const maxLine = 1 << 20

// load reads one JSON policy per line, by id.
func load(path string) (map[string]json.RawMessage, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		zr, err := gzip.NewReader(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		defer zr.Close()
		r = zr
	}
	out := map[string]json.RawMessage{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), maxLine)
	for n := 1; sc.Scan(); n++ {
		var p struct {
			ID string `json:"id"`
		}
		line := append(json.RawMessage(nil), sc.Bytes()...)
		if err := json.Unmarshal(line, &p); err != nil || p.ID == "" {
			return nil, fmt.Errorf("%s:%d: want a policy with an id", path, n)
		}
		out[p.ID] = line
	}
	return out, sc.Err()
}

// handler serves policies.
func handler(policies map[string]json.RawMessage) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /policies/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := policies[r.PathValue("id")]
		if !ok {
			http.Error(w, "no such policy", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(p)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}

func main() {
	addr := flag.String("addr", ":8081", "where to listen")
	data := flag.String("data", "/data/policies.jsonl.gz", "the policies, one JSON object per line (gzipped if .gz)")
	flag.Parse()
	policies, err := load(*data)
	if err != nil {
		log.Fatalf("loading the policies: %v", err)
	}
	log.Printf("policy admin on %s: %d policies", *addr, len(policies))
	log.Fatal(http.ListenAndServe(*addr, handler(policies)))
}
