//go:build integration

// Run against a Postgres with pgvector (PG* variables), e.g.
//
//	docker run -d -p 55432:5432 -e POSTGRES_PASSWORD=x pgvector/pgvector:1.0.0-pg19-trixie
//	PGHOST=localhost PGPORT=55432 PGUSER=postgres PGPASSWORD=x go test -tags integration ./internal/store/postgres
package postgres

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/h4rdm0d3/policydesk-claims/internal/claims"
	"github.com/h4rdm0d3/policydesk-claims/internal/ingest"
	"github.com/h4rdm0d3/policydesk-claims/migrations"
)

func store(t *testing.T) Store {
	t.Helper()
	ctx := context.Background()
	db, err := pgxpool.New(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	for _, q := range []string{
		`create extension if not exists vector`,
		`drop table if exists claims, chunks, schema_migrations cascade`,
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, db, migrations.Files, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	return Store{DB: db}
}

func TestClaims(t *testing.T) {
	s, ctx := store(t), context.Background()
	for range 2 {
		if err := s.Submit(ctx, "c1", []byte(`{"id": "c1", "amount_eur": 900}`)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Submit(ctx, "c2", []byte(`{"id": "c2"}`)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Lookup(ctx, "nope"); !errors.Is(err, claims.ErrNotFound) {
		t.Fatalf("unknown claim: %v", err)
	}

	// Two workers at once take different claims (skip locked).
	c1, done1, ok1, err := s.Next(ctx)
	if err != nil || !ok1 || c1.ID != "c1" || c1.AmountEUR != 900 {
		t.Fatalf("first: %+v %v %v", c1, ok1, err)
	}
	c2, done2, ok2, err := s.Next(ctx)
	if err != nil || !ok2 || c2.ID != "c2" {
		t.Fatalf("second, while the first is held: %+v %v %v", c2, ok2, err)
	}
	if _, _, ok, _ := s.Next(ctx); ok {
		t.Fatal("a third claim while both are held")
	}

	// A failure hands c2 back; c1's answer sticks.
	if err := done2(claims.Answer{}, errors.New("gateway down")); err != nil {
		t.Fatal(err)
	}
	if err := done1(claims.Answer{Decision: claims.Approve, PayoutEUR: 650, Cites: []string{"a.md"}}, nil); err != nil {
		t.Fatal(err)
	}
	if st, a, err := s.Lookup(ctx, "c1"); err != nil || st != claims.Decided || a.Decision != claims.Approve || a.PayoutEUR != 650 || a.Cites[0] != "a.md" {
		t.Fatalf("c1: %s %+v %v", st, a, err)
	}
	if st, _, _ := s.Lookup(ctx, "c2"); st != claims.Pending {
		t.Fatalf("c2 after a failure: %s, want pending", st)
	}
	c, done, ok, _ := s.Next(ctx)
	if !ok || c.ID != "c2" {
		t.Fatalf("c2 isn't offered again: %+v %v", c, ok)
	}
	// Every Next is settled: an unsettled one holds its connection.
	if err := done(claims.Answer{Decision: claims.Refer}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestChunks(t *testing.T) {
	s, ctx := store(t), context.Background()
	vec := func(i int) []float32 {
		v := make([]float32, 384)
		v[i] = 1
		return v
	}
	if err := s.Replace(ctx, []ingest.Chunk{{Source: "old.md", Text: "old", Embedding: vec(0)}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Replace(ctx, []ingest.Chunk{
		{Source: "flood.md", Text: "flood", Embedding: vec(1)},
		{Source: "fire.md", Text: "fire", Embedding: vec(2)},
	}); err != nil {
		t.Fatal(err)
	}
	near, err := s.Nearest(ctx, vec(2), 5)
	if err != nil || len(near) != 2 || near[0].Source != "fire.md" {
		t.Fatalf("nearest: %+v %v (replace keeps only the new chunks, fire first)", near, err)
	}
}
