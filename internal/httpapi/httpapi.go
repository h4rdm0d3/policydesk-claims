// Package httpapi is the claims API over HTTP (docs/claims-api.md):
//
//	POST /claims        a claim; Idempotency-Key: its id. 202 {"status": "pending"}
//	GET  /claims/{id}   202 {"status": "pending"}, or 200 with the answer
//	GET  /healthz       200 once the database answers
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/h4rdm0d3/policydesk-claims/internal/claims"
)

// maxBody is the largest claim taken: a claim with its evidence is a few KB.
const maxBody = 1 << 20

// Claims is what the API needs of the claims service.
type Claims interface {
	Submit(ctx context.Context, key string, body []byte) error
	Lookup(ctx context.Context, id string) (claims.Status, claims.Answer, error)
}

// Handler serves the API.
func Handler(svc Claims, healthy func(context.Context) error, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /claims", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "body too large or unreadable"})
			return
		}
		switch err := svc.Submit(r.Context(), r.Header.Get("Idempotency-Key"), body); {
		case errors.Is(err, claims.ErrInvalid):
			reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		case err != nil:
			log.Error("submitting a claim", "err", err)
			reply(w, http.StatusInternalServerError, nil)
		default:
			reply(w, http.StatusAccepted, map[string]claims.Status{"status": claims.Pending})
		}
	})
	mux.HandleFunc("GET /claims/{id}", func(w http.ResponseWriter, r *http.Request) {
		status, answer, err := svc.Lookup(r.Context(), r.PathValue("id"))
		switch {
		case errors.Is(err, claims.ErrNotFound):
			reply(w, http.StatusNotFound, map[string]string{"error": "no such claim"})
		case err != nil:
			log.Error("looking up a claim", "err", err)
			reply(w, http.StatusInternalServerError, nil)
		case status != claims.Decided:
			reply(w, http.StatusAccepted, map[string]claims.Status{"status": status})
		default:
			reply(w, http.StatusOK, answer)
		}
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := healthy(r.Context()); err != nil {
			reply(w, http.StatusServiceUnavailable, nil)
			return
		}
		reply(w, http.StatusOK, nil)
	})
	return mux
}

func reply(w http.ResponseWriter, status int, body any) {
	if body == nil {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

// Health serves only GET /healthz: the ingest and decide roles' probe.
func Health(healthy func(context.Context) error) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := healthy(r.Context()); err != nil {
			reply(w, http.StatusServiceUnavailable, nil)
			return
		}
		reply(w, http.StatusOK, nil)
	})
	return mux
}
