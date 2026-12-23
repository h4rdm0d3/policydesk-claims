// Package postgres keeps claims and the wiki's chunks in Postgres: a
// claims.Store, a decide.Queue, an ingest.Store and a search.Index.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/h4rdm0d3/policydesk-claims/internal/claims"
	"github.com/h4rdm0d3/policydesk-claims/internal/decide"
	"github.com/h4rdm0d3/policydesk-claims/internal/ingest"
)

// Store is Postgres.
type Store struct{ DB *pgxpool.Pool }

// Submit records a claim as pending; the same id again changes nothing.
func (s Store) Submit(ctx context.Context, id string, body []byte) error {
	_, err := s.DB.Exec(ctx, `insert into claims (id, body) values ($1, $2) on conflict (id) do nothing`, id, body)
	return err
}

// Lookup is a claim's status and answer.
func (s Store) Lookup(ctx context.Context, id string) (claims.Status, claims.Answer, error) {
	var (
		status   claims.Status
		decision *string
		payout   *int32
		cites    []string
	)
	err := s.DB.QueryRow(ctx, `select status, decision, payout_eur, cites from claims where id = $1`, id).Scan(&status, &decision, &payout, &cites)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", claims.Answer{}, claims.ErrNotFound
	}
	if err != nil || status != claims.Decided {
		return status, claims.Answer{}, err
	}
	a := claims.Answer{Decision: claims.Decision(deref(decision)), Cites: cites}
	if payout != nil {
		a.PayoutEUR = int(*payout)
	}
	if a.Cites == nil {
		a.Cites = []string{}
	}
	return status, a, nil
}

// Next takes the oldest pending claim, held (row-locked, skipped by other
// workers) until done. Always call done: until then the claim's
// transaction holds one of the pool's connections.
func (s Store) Next(ctx context.Context) (claims.Filed, func(claims.Answer, error) error, bool, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return claims.Filed{}, nil, false, err
	}
	var body []byte
	err = tx.QueryRow(ctx, `select body from claims where status = 'pending' order by received_at limit 1 for update skip locked`).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return claims.Filed{}, nil, false, tx.Rollback(ctx)
	}
	if err != nil {
		tx.Rollback(ctx)
		return claims.Filed{}, nil, false, err
	}
	var c claims.Filed
	if err := json.Unmarshal(body, &c); err != nil {
		tx.Rollback(ctx)
		return claims.Filed{}, nil, false, err
	}
	done := func(a claims.Answer, failed error) error {
		// Use a fresh context: the claim is answered even while shutting down.
		ctx := context.WithoutCancel(ctx)
		if failed != nil {
			return tx.Rollback(ctx) // still pending: another worker tries again
		}
		if _, err := tx.Exec(ctx, `update claims set status = 'decided', decision = $2, payout_eur = $3, cites = $4, decided_at = now() where id = $1`,
			c.ID, a.Decision, a.PayoutEUR, a.Cites); err != nil {
			tx.Rollback(ctx)
			return err
		}
		return tx.Commit(ctx)
	}
	return c, done, true, nil
}

// Replace swaps every chunk for chunks, in one transaction.
func (s Store) Replace(ctx context.Context, chunks []ingest.Chunk) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `truncate chunks`); err != nil {
			return err
		}
		// Inserts, batched: COPY's binary form can't take a vector as text.
		var batch pgx.Batch
		for _, c := range chunks {
			batch.Queue(`insert into chunks (source, text, embedding) values ($1, $2, $3::vector)`, c.Source, c.Text, vector(c.Embedding))
		}
		return tx.SendBatch(ctx, &batch).Close()
	})
}

// Nearest is the k chunks nearest vec, by cosine distance.
func (s Store) Nearest(ctx context.Context, vec []float32, k int) ([]decide.Passage, error) {
	rows, err := s.DB.Query(ctx, `select source, text from chunks order by embedding <=> $1::vector limit $2`, vector(vec), k)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (decide.Passage, error) {
		var p decide.Passage
		return p, r.Scan(&p.Source, &p.Text)
	})
}

// vector is v as pgvector's text form, [1,2,3].
func vector(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(x), 'f', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
