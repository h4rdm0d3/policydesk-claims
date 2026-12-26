// claims is PolicyDesk's claims service, one binary in three roles:
//
//	claims api      the HTTP API brokers send claims to
//	claims ingest   puts the wiki into the vector store, once, at start
//	claims decide   decides pending claims, one at a time
//
// main reads the config and wires the parts together; nothing else does.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/h4rdm0d3/policydesk-claims/internal/claims"
	"github.com/h4rdm0d3/policydesk-claims/internal/config"
	"github.com/h4rdm0d3/policydesk-claims/internal/decide"
	"github.com/h4rdm0d3/policydesk-claims/internal/gateway"
	"github.com/h4rdm0d3/policydesk-claims/internal/httpapi"
	"github.com/h4rdm0d3/policydesk-claims/internal/ingest"
	"github.com/h4rdm0d3/policydesk-claims/internal/policies"
	"github.com/h4rdm0d3/policydesk-claims/internal/search"
	"github.com/h4rdm0d3/policydesk-claims/internal/store/postgres"
	"github.com/h4rdm0d3/policydesk-claims/internal/wiki"
	"github.com/h4rdm0d3/policydesk-claims/migrations"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	if len(os.Args) != 2 {
		return errors.New("usage: claims api|ingest|decide")
	}
	role := os.Args[1]
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, "")
	if err != nil {
		return fmt.Errorf("connecting to Postgres: %w", err)
	}
	defer db.Close()
	if err := postgres.Migrate(ctx, db, migrations.Files, log); err != nil {
		return fmt.Errorf("migrating: %w", err)
	}
	store := postgres.Store{DB: db}
	gw := gateway.Client{
		BaseURL: cfg.GatewayURL, Key: cfg.GatewayKey, ChatModel: cfg.ChatModel, EmbedModel: cfg.EmbedModel,
		HTTP: &http.Client{Timeout: cfg.GatewayTimeout},
	}

	switch role {
	case "api":
		return serve(ctx, cfg, httpapi.Handler(claims.NewService(store), db.Ping, log), log)
	case "ingest":
		n, err := ingest.Ingester{Source: wiki.Dir(cfg.WikiDir), Embedder: gw, Store: store, Size: cfg.ChunkSize, Batch: cfg.EmbedBatch}.Run(ctx)
		if err != nil {
			return fmt.Errorf("ingesting the wiki: %w", err)
		}
		log.Info("ingested the wiki", "chunks", n)
		// Done: stay up (a Deployment restarts what exits), serving health.
		return serve(ctx, cfg, httpapi.Health(db.Ping), log)
	case "decide":
		w := decide.Worker{
			Queue: store,
			Decider: decide.Decider{
				Policies:  policies.Client{BaseURL: cfg.PoliciesURL, HTTP: &http.Client{Timeout: cfg.PoliciesTimeout}},
				Retriever: search.Retriever{Embedder: gw, Index: store}, Model: gw, TopK: cfg.TopK,
			},
			Idle: cfg.Idle,
			Log:  log,
		}
		go serve(ctx, cfg, httpapi.Health(db.Ping), log)
		return w.Run(ctx)
	}
	return fmt.Errorf("unknown role %q: want api, ingest or decide", role)
}

// serve serves h on cfg.ListenAddr until ctx is done, then gives in-flight
// requests cfg.ShutdownTimeout to finish.
func serve(ctx context.Context, cfg config.Config, h http.Handler, log *slog.Logger) error {
	srv := &http.Server{Addr: cfg.ListenAddr, Handler: h}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", cfg.ListenAddr)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdown)
}
