// Package claims is what a broker sends and what PolicyDesk answers: the
// claim as filed, its answer, and taking claims in (Service). Deciding them
// is package decide's.
package claims

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Filed is a claim as a broker sends it (docs/claims-api.md).
type Filed struct {
	ID                string     `json:"id"`
	BrokerID          string     `json:"broker_id"`
	PolicyID          string     `json:"policy_id"`
	Product           string     `json:"product"`
	Peril             string     `json:"peril"`
	LossDate          time.Time  `json:"loss_date"`
	NotifiedOn        time.Time  `json:"notified_on"`
	ReportedCauseDate time.Time  `json:"reported_cause_date"`
	UnoccupiedDays    int        `json:"unoccupied_days"`
	AmountEUR         int        `json:"amount_eur"`
	Description       string     `json:"description"`
	Evidence          []Evidence `json:"evidence"`
}

// Evidence is a document sent with a claim.
type Evidence struct {
	Kind      string    `json:"kind"`
	Author    string    `json:"author"`
	WrittenOn time.Time `json:"written_on"`
	Text      string    `json:"text"`
}

// Decision is what happens to a claim.
type Decision string

// Decisions.
const (
	Approve Decision = "approve"
	Deny    Decision = "deny"
	// Refer: no clause decides it; a person must.
	Refer Decision = "refer"
)

// Valid says whether d is one of the three.
func (d Decision) Valid() bool { return d == Approve || d == Deny || d == Refer }

// Answer is a decided claim's answer, as the broker gets it.
type Answer struct {
	Decision  Decision `json:"decision"`
	PayoutEUR int      `json:"payout_eur"`
	Cites     []string `json:"cites"`
}

// Status is where a claim is.
type Status string

// Statuses.
const (
	Pending Status = "pending"
	Decided Status = "decided"
)

// Errors the API maps to responses.
var (
	ErrNotFound = errors.New("no such claim")
	ErrInvalid  = errors.New("invalid claim")
)

// Store keeps claims and their answers.
type Store interface {
	// Submit records a claim as pending. Sent again (the same id), it
	// changes nothing: brokers' requests are idempotent.
	Submit(ctx context.Context, id string, body []byte) error
	// Lookup is a claim's status, and its answer once decided.
	Lookup(ctx context.Context, id string) (Status, Answer, error)
}

// Service takes claims in and says where they are.
type Service struct{ store Store }

// NewService is a Service on store.
func NewService(store Store) Service { return Service{store: store} }

// Submit takes in a claim, sent with idempotency key key: the claim's id.
func (s Service) Submit(ctx context.Context, key string, body []byte) error {
	var c Filed
	if err := json.Unmarshal(body, &c); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if c.ID == "" || c.ID != key {
		return fmt.Errorf("%w: the Idempotency-Key must be the claim's id", ErrInvalid)
	}
	return s.store.Submit(ctx, c.ID, body)
}

// Lookup is a claim's status and, once decided, its answer.
func (s Service) Lookup(ctx context.Context, id string) (Status, Answer, error) {
	return s.store.Lookup(ctx, id)
}
