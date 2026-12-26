package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPolicies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policies.jsonl")
	line := `{"id":"harbour-mutual-p00002","start":"2022-09-20T00:00:00Z","schedule":{"voluntary_excess_eur":500}}`
	if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	policies, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	h := handler(policies)
	for target, want := range map[string]int{
		"/policies/harbour-mutual-p00002": http.StatusOK,
		"/policies/nobody":                http.StatusNotFound,
		"/healthz":                        http.StatusOK,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", target, rec.Code, want)
		}
		if target == "/policies/harbour-mutual-p00002" && rec.Body.String() != line {
			t.Errorf("%s: %q", target, rec.Body.String())
		}
	}
}

// The brokers' policies, as the image carries them.
func TestTestdata(t *testing.T) {
	policies, err := load("../../testdata/policies.jsonl.gz")
	if err != nil {
		t.Fatal(err)
	}
	if len(policies) < 1000 {
		t.Errorf("%d policies", len(policies))
	}
}

func TestBadLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policies.jsonl")
	if err := os.WriteFile(path, []byte("{\"start\":\"2022\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := load(path); err == nil {
		t.Error("a policy without an id loaded")
	}
}
