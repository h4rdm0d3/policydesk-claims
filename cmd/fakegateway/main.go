// fakegateway stands in for the lab's model gateway when there's no GPU:
// the same OpenAI-compatible API, no model behind it. For running the
// service on a laptop and in tests, never for a real check.
//
//	fakegateway [-addr :8081]
//
// Embeddings hash each word into one of 384 dimensions (normalised), so
// texts sharing words are near each other. Chat approves every claim for
// its full amount, citing the first passage it was shown: a bad model,
// so wrong answers show up in scoring.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"hash/fnv"
	"log"
	"math"
	"net/http"
	"regexp"
	"strings"
)

// dims matches the starter's chunks table, vector(384).
const dims = 384

var (
	words  = regexp.MustCompile(`[\p{L}\p{N}]+`)
	amount = regexp.MustCompile(`Amount claimed: €(\d+)`)
	source = regexp.MustCompile(`--- source: (\S+)`)
)

func embed(text string) []float32 {
	v := make([]float64, dims)
	for _, w := range words.FindAllString(strings.ToLower(text), -1) {
		h := fnv.New32a()
		h.Write([]byte(w))
		v[h.Sum32()%dims]++
	}
	var norm float64
	for _, x := range v {
		norm += x * x
	}
	out := make([]float32, dims)
	for i, x := range v {
		if norm > 0 {
			out[i] = float32(x / math.Sqrt(norm))
		}
	}
	// pgvector can't take an all-zero vector for cosine distance.
	if norm == 0 {
		out[0] = 1
	}
	return out
}

func main() {
	addr := flag.String("addr", ":8081", "where to listen")
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/embeddings", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		data := make([]map[string]any, len(in.Input))
		for i, t := range in.Input {
			data[i] = map[string]any{"index": i, "embedding": embed(t)}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	})
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Messages []struct{ Content string } `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Messages) == 0 {
			http.Error(w, "want messages", http.StatusBadRequest)
			return
		}
		prompt := in.Messages[len(in.Messages)-1].Content
		pay, cite := "0", ""
		if m := amount.FindStringSubmatch(prompt); m != nil {
			pay = m[1]
		}
		if m := source.FindStringSubmatch(prompt); m != nil {
			cite = m[1]
		}
		reply := fmt.Sprintf(`{"decision": "approve", "payout_eur": %s, "cites": [%q]}`, pay, cite)
		json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": reply}}}})
	})
	log.Printf("fake gateway on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
