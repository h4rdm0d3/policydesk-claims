// Package config reads the service's settings from the environment, all in
// one place, and refuses to start on a missing or bad one. Postgres is
// configured separately, by the standard PG* variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config is the service's settings.
type Config struct {
	// ListenAddr is where the API listens, e.g. ":8080" (role api).
	ListenAddr string
	// GatewayURL, GatewayKey: the lab's model gateway and this lab's key.
	// ChatModel and EmbedModel name its models.
	GatewayURL, GatewayKey, ChatModel, EmbedModel string
	// GatewayTimeout bounds one call to the gateway.
	GatewayTimeout time.Duration
	// PoliciesURL is the brokers' policy administration system (role
	// decide); PoliciesTimeout bounds one call to it.
	PoliciesURL     string
	PoliciesTimeout time.Duration
	// WikiDir is where the brokers' wikis are (role ingest).
	WikiDir string
	// ChunkSize is a chunk's length in characters; EmbedBatch how many go
	// to the gateway at once (role ingest).
	ChunkSize, EmbedBatch int
	// TopK is how many passages the model reads per claim; Idle how long a
	// worker waits when there's nothing to decide (role decide).
	TopK int
	Idle time.Duration
	// ShutdownTimeout is how long in-flight work gets when told to stop.
	ShutdownTimeout time.Duration
}

// FromEnv reads the Config from the environment.
func FromEnv() (Config, error) {
	r := reader{}
	c := Config{
		ListenAddr:      r.str("LISTEN_ADDR"),
		GatewayURL:      r.str("GATEWAY_URL"),
		GatewayKey:      r.str("GATEWAY_KEY"),
		ChatModel:       r.str("CHAT_MODEL"),
		EmbedModel:      r.str("EMBED_MODEL"),
		GatewayTimeout:  r.duration("GATEWAY_TIMEOUT"),
		PoliciesURL:     r.str("POLICIES_URL"),
		PoliciesTimeout: r.duration("POLICIES_TIMEOUT"),
		WikiDir:         r.str("WIKI_DIR"),
		ChunkSize:       r.positive("CHUNK_SIZE"),
		EmbedBatch:      r.positive("EMBED_BATCH"),
		TopK:            r.positive("TOP_K"),
		Idle:            r.duration("IDLE"),
		ShutdownTimeout: r.duration("SHUTDOWN_TIMEOUT"),
	}
	return c, errors.Join(r.errs...)
}

// reader collects every problem, so one start reports them all.
type reader struct{ errs []error }

func (r *reader) str(name string) string {
	v := os.Getenv(name)
	if v == "" {
		r.errs = append(r.errs, fmt.Errorf("%s is required", name))
	}
	return v
}

func (r *reader) positive(name string) int {
	v := r.str(name)
	n, err := strconv.Atoi(v)
	if v != "" && (err != nil || n <= 0) {
		r.errs = append(r.errs, fmt.Errorf("%s: want a positive whole number, got %q", name, v))
	}
	return n
}

func (r *reader) duration(name string) time.Duration {
	v := r.str(name)
	d, err := time.ParseDuration(v)
	if v != "" && (err != nil || d <= 0) {
		r.errs = append(r.errs, fmt.Errorf("%s: want a duration like 30s, got %q", name, v))
	}
	return d
}
