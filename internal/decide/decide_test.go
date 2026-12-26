package decide

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/h4rdm0d3/policydesk-claims/internal/claims"
	"github.com/h4rdm0d3/policydesk-claims/internal/policies"
)

type fixedPolicies map[string]policies.Policy

func (f fixedPolicies) Policy(_ context.Context, id string) (policies.Policy, error) {
	p, ok := f[id]
	if !ok {
		return policies.Policy{}, policies.ErrNotFound
	}
	return p, nil
}

var lanternP1 = fixedPolicies{"lantern-p1": {ID: "lantern-p1", WordingID: "lantern/home", Schedule: policies.Schedule{VoluntaryExcessEUR: 250}}}

type fixedRetriever []Passage

func (f fixedRetriever) Retrieve(context.Context, string, int) ([]Passage, error) { return f, nil }

type fixedModel struct {
	reply  string
	prompt *string
}

func (m fixedModel) Complete(_ context.Context, _, user string) (string, error) {
	if m.prompt != nil {
		*m.prompt = user
	}
	return m.reply, nil
}

func TestDecide(t *testing.T) {
	var seen string
	d := Decider{
		Policies:  lanternP1,
		Retriever: fixedRetriever{{Source: "lantern/home/v2.md", Text: "You pay the first €350."}},
		Model:     fixedModel{reply: "Sure. {\"decision\": \"approve\", \"payout_eur\": 1650, \"cites\": [\"lantern/home/v2.md\"]}", prompt: &seen},
		TopK:      3,
	}
	c := claims.Filed{ID: "c1", PolicyID: "lantern-p1", Peril: "escape_of_water", AmountEUR: 2000, Description: "a pipe burst", Evidence: []claims.Evidence{{Kind: "leak_detection_report", Text: "sudden"}}}
	a, err := d.Decide(context.Background(), c)
	if err != nil || a.Decision != claims.Approve || a.PayoutEUR != 1650 || len(a.Cites) != 1 || a.Cites[0] != "lantern/home/v2.md" {
		t.Fatalf("got %+v, %v", a, err)
	}
	for _, want := range []string{"a pipe burst", "€2000", "leak_detection_report", "source: lantern/home/v2.md", "wording lantern/home", "Voluntary excess: €250"} {
		if !strings.Contains(seen, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
}

// A policy the system doesn't have is a refer, without asking the model.
func TestUnknownPolicy(t *testing.T) {
	d := Decider{Policies: lanternP1, Retriever: fixedRetriever{}, Model: fixedModel{reply: `{"decision": "approve", "payout_eur": 1}`}}
	a, err := d.Decide(context.Background(), claims.Filed{ID: "c2", PolicyID: "nobody"})
	if err != nil || a.Decision != claims.Refer {
		t.Fatalf("got %+v, %v", a, err)
	}
}

// A reply that isn't a valid answer is a refer, and only approvals pay.
func TestParse(t *testing.T) {
	for reply, want := range map[string]claims.Answer{
		"no JSON here":                               {Decision: claims.Refer},
		`{"decision": "maybe"}`:                      {Decision: claims.Refer},
		`{"decision": "deny", "payout_eur": 500}`:    {Decision: claims.Deny},
		`{"decision": "approve", "payout_eur": 500}`: {Decision: claims.Approve, PayoutEUR: 500},
	} {
		if got := parse(reply); got.Decision != want.Decision || got.PayoutEUR != want.PayoutEUR {
			t.Errorf("%q: %+v, want %+v", reply, got, want)
		}
	}
}

// oneClaim hands out one claim, then stops the worker.
type oneClaim struct {
	c      claims.Filed
	given  bool
	stop   context.CancelFunc
	answer *claims.Answer
	failed *error
}

func (q *oneClaim) Next(context.Context) (claims.Filed, func(claims.Answer, error) error, bool, error) {
	if q.given {
		q.stop()
		return claims.Filed{}, nil, false, nil
	}
	q.given = true
	return q.c, func(a claims.Answer, err error) error { *q.answer, *q.failed = a, err; return nil }, true, nil
}

type brokenModel struct{}

func (brokenModel) Complete(context.Context, string, string) (string, error) {
	return "", errors.New("gateway down")
}

// A claim the worker can't decide is handed back with the error: it stays
// pending for another try.
func TestWorkerHandsBackFailures(t *testing.T) {
	var a claims.Answer
	var failed error
	ctx, cancel := context.WithCancel(context.Background())
	q := &oneClaim{c: claims.Filed{ID: "c1", PolicyID: "lantern-p1"}, stop: cancel, answer: &a, failed: &failed}
	w := Worker{Queue: q, Decider: Decider{Policies: lanternP1, Retriever: fixedRetriever{}, Model: brokenModel{}, TopK: 1}, Idle: 1, Log: discard()}
	w.Run(ctx)
	if failed == nil {
		t.Fatal("the failure wasn't handed back")
	}
}

func TestCite(t *testing.T) {
	for in, want := range map[string]string{
		"harbour-mutual/policies/home/v4.md":      "harbour-mutual/home@4#flood",
		"harbour-mutual/sops/claims-intake/v2.md": "harbour-mutual/sops/claims-intake/v2.md",
		"lantern/home/v2.md":                      "lantern/home/v2.md",
	} {
		if got := Cite(in, "flood"); got != want {
			t.Errorf("Cite(%q) = %q, want %q", in, got, want)
		}
	}
}
