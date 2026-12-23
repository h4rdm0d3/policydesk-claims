package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/h4rdm0d3/policydesk-claims/internal/claims"
)

type fakeClaims struct{ decided bool }

func (f fakeClaims) Submit(_ context.Context, key string, body []byte) error {
	if key == "" {
		return claims.ErrInvalid
	}
	return nil
}

func (f fakeClaims) Lookup(_ context.Context, id string) (claims.Status, claims.Answer, error) {
	switch {
	case id == "missing":
		return "", claims.Answer{}, claims.ErrNotFound
	case f.decided:
		return claims.Decided, claims.Answer{Decision: claims.Deny, Cites: []string{}}, nil
	}
	return claims.Pending, claims.Answer{}, nil
}

func TestAPI(t *testing.T) {
	ok := func(context.Context) error { return nil }
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for name, tc := range map[string]struct {
		svc          fakeClaims
		method, path string
		key          string
		status       int
		body         string
	}{
		"submit":  {fakeClaims{}, "POST", "/claims", "c1", 202, `"pending"`},
		"no key":  {fakeClaims{}, "POST", "/claims", "", 400, "error"},
		"pending": {fakeClaims{}, "GET", "/claims/c1", "", 202, `"pending"`},
		"decided": {fakeClaims{decided: true}, "GET", "/claims/c1", "", 200, `"decision":"deny"`},
		"unknown": {fakeClaims{}, "GET", "/claims/missing", "", 404, "no such claim"},
		"health":  {fakeClaims{}, "GET", "/healthz", "", 200, ""},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"id": "c1"}`))
		if tc.key != "" {
			req.Header.Set("Idempotency-Key", tc.key)
		}
		rec := httptest.NewRecorder()
		Handler(tc.svc, ok, log).ServeHTTP(rec, req)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.body) {
			t.Errorf("%s: %d %s, want %d with %q", name, rec.Code, rec.Body.String(), tc.status, tc.body)
		}
	}
	_ = http.StatusOK
}
