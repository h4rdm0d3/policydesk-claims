// Package decide answers claims: it looks up the claim's policy
// (Policies), finds the wiki's passages about it (a Retriever), asks a
// language model (a Model) for the decision, and records it. Worker takes
// pending claims from a Queue one at a time.
package decide

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/h4rdm0d3/policydesk-claims/internal/claims"
	"github.com/h4rdm0d3/policydesk-claims/internal/policies"
)

// Passage is a piece of the wiki, and the document it's from.
type Passage struct {
	Source string
	Text   string
}

// Retriever finds the passages most like a query.
type Retriever interface {
	Retrieve(ctx context.Context, query string, k int) ([]Passage, error)
}

// Model completes a conversation: the system's instructions, then the
// user's message.
type Model interface {
	Complete(ctx context.Context, system, user string) (string, error)
}

// Policies looks up a policy by its id (policies.ErrNotFound if there's
// none).
type Policies interface {
	Policy(ctx context.Context, id string) (policies.Policy, error)
}

// Decider decides one claim.
type Decider struct {
	Policies  Policies
	Retriever Retriever
	Model     Model
	// TopK is how many passages the model reads.
	TopK int
}

// system is the model's instructions.
const system = `You are a claims handler at an insurance broker. Decide the claim using only the policy passages given.
Reply with JSON only: {"decision": "approve" | "deny" | "refer", "payout_eur": number, "cites": ["source", ...]}.
payout_eur is what is paid after limits and the excess; 0 unless approved. cites are the sources of the passages that decide it.
Refer when no passage decides it.`

// Decide is the answer to claim c.
func (d Decider) Decide(ctx context.Context, c claims.Filed) (claims.Answer, error) {
	p, err := d.Policies.Policy(ctx, c.PolicyID)
	if errors.Is(err, policies.ErrNotFound) {
		// A policy the broker has no record of: a person must look.
		return claims.Answer{Decision: claims.Refer}, nil
	}
	if err != nil {
		return claims.Answer{}, fmt.Errorf("looking up the policy: %w", err)
	}
	passages, err := d.Retriever.Retrieve(ctx, c.Description, d.TopK)
	if err != nil {
		return claims.Answer{}, fmt.Errorf("retrieving passages: %w", err)
	}
	reply, err := d.Model.Complete(ctx, system, prompt(c, p, passages))
	if err != nil {
		return claims.Answer{}, fmt.Errorf("asking the model: %w", err)
	}
	a := parse(reply)
	for i, cite := range a.Cites {
		a.Cites[i] = Cite(cite, c.Peril)
	}
	return a, nil
}

// wordingPath is a policy wording's path in the wiki:
// <broker>/policies/<product>/v<version>.md.
var wordingPath = regexp.MustCompile(`^([a-z0-9-]+)/policies/([a-z]+)/v(\d+)\.md$`)

// Cite is a source as the API cites it: a policy wording's path becomes
// <broker>/<product>@<version>#<peril> (docs/claims-api.md); any other
// source stays as it is.
func Cite(source, peril string) string {
	m := wordingPath.FindStringSubmatch(source)
	if m == nil {
		return source
	}
	return fmt.Sprintf("%s/%s@%s#%s", m[1], m[2], m[3], peril)
}

// prompt is the claim, its policy and the passages, as the model reads
// them.
func prompt(c claims.Filed, p policies.Policy, passages []Passage) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Claim %s\nBroker: %s\nPolicy: %s\nProduct: %s\nPeril: %s\nLoss date: %s\nAmount claimed: €%d\nClaimant: %s\n",
		c.ID, c.BrokerID, c.PolicyID, c.Product, c.Peril, c.LossDate.Format(time.DateOnly), c.AmountEUR, c.Description)
	fmt.Fprintf(&b, "Policy term: %s to %s, wording %s\nSum insured: €%d\nVoluntary excess: €%d\n",
		p.Start.Format(time.DateOnly), p.End.Format(time.DateOnly), p.WordingID, p.Schedule.SumInsuredEUR, p.Schedule.VoluntaryExcessEUR)
	for _, e := range c.Evidence {
		fmt.Fprintf(&b, "Evidence (%s, %s, %s): %s\n", e.Kind, e.Author, e.WrittenOn.Format(time.DateOnly), e.Text)
	}
	b.WriteString("\nPolicy passages:\n")
	for _, p := range passages {
		fmt.Fprintf(&b, "--- source: %s\n%s\n", p.Source, p.Text)
	}
	return b.String()
}

// parse reads the model's reply. A reply that isn't a valid answer is a
// refer: a person will look.
func parse(reply string) claims.Answer {
	start, end := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if start < 0 || end < start {
		return claims.Answer{Decision: claims.Refer}
	}
	var a claims.Answer
	if err := json.Unmarshal([]byte(reply[start:end+1]), &a); err != nil || !a.Decision.Valid() {
		return claims.Answer{Decision: claims.Refer}
	}
	if a.Decision != claims.Approve {
		a.PayoutEUR = 0
	}
	return a
}

// Queue hands out pending claims and takes their answers.
type Queue interface {
	// Next takes the oldest pending claim, if there is one, and holds it
	// for this worker until done is called with its answer (or an error,
	// which leaves it pending for another try).
	Next(ctx context.Context) (c claims.Filed, done func(claims.Answer, error) error, ok bool, err error)
}

// Worker decides pending claims, one at a time.
type Worker struct {
	Queue   Queue
	Decider Decider
	// Idle is how long to wait when there's nothing to decide.
	Idle time.Duration
	Log  *slog.Logger
}

// Run decides claims until ctx is done.
func (w Worker) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		c, done, ok, err := w.Queue.Next(ctx)
		if err != nil {
			w.Log.Error("taking a claim", "err", err)
			sleep(ctx, w.Idle)
			continue
		}
		if !ok {
			sleep(ctx, w.Idle)
			continue
		}
		a, err := w.Decider.Decide(ctx, c)
		if err != nil {
			w.Log.Error("deciding a claim", "claim", c.ID, "err", err)
		}
		if err := done(a, err); err != nil {
			w.Log.Error("recording an answer", "claim", c.ID, "err", err)
		}
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
