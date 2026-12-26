// Package policies is the brokers' policy administration system: a
// policy's holder, wording, term and schedule, by its id
// (docs/api.md). Client is a decide.Policies.
package policies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Policy is a policy as the system keeps it.
type Policy struct {
	ID       string `json:"id"`
	BrokerID string `json:"broker_id"`
	// WordingID is the product's wording, e.g. harbour-mutual/home; the
	// version that applies is a question of dates.
	WordingID string `json:"wording_id"`
	// Start and End are its term: it covers losses from Start until End.
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Schedule Schedule  `json:"schedule"`
}

// Schedule is what this policy's holder chose.
type Schedule struct {
	// SumInsuredEUR is what it insures, if it says (0: not given).
	SumInsuredEUR int `json:"sum_insured_eur"`
	// VoluntaryExcessEUR is excess the holder took on, on top of the
	// wording's.
	VoluntaryExcessEUR int `json:"voluntary_excess_eur"`
}

// ErrNotFound: the system has no such policy.
var ErrNotFound = errors.New("no such policy")

// Client calls the policy administration system.
type Client struct {
	// BaseURL is its address, e.g. http://policies.lab-system:8081.
	BaseURL string
	HTTP    *http.Client
}

// Policy is the policy with id id.
func (c Client) Policy(ctx context.Context, id string) (Policy, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/policies/"+url.PathEscape(id), nil)
	if err != nil {
		return Policy{}, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Policy{}, fmt.Errorf("asking for policy %s: %w", id, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Policy{}, fmt.Errorf("policy %s: %w", id, ErrNotFound)
	default:
		return Policy{}, fmt.Errorf("policy %s: the policy system answered %s", id, resp.Status)
	}
	var p Policy
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		return Policy{}, fmt.Errorf("policy %s: %w", id, err)
	}
	return p, nil
}
