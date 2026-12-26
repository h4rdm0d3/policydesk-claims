package policies

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/policies/harbour-mutual-p00002" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"id":"harbour-mutual-p00002","broker_id":"harbour-mutual","wording_id":"harbour-mutual/motor","start":"2022-09-20T00:00:00Z","end":"2023-09-20T00:00:00Z","schedule":{"sum_insured_eur":35000,"voluntary_excess_eur":500}}`))
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL, HTTP: srv.Client()}

	p, err := c.Policy(context.Background(), "harbour-mutual-p00002")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2022, 9, 20, 0, 0, 0, 0, time.UTC)
	if p.WordingID != "harbour-mutual/motor" || !p.Start.Equal(start) || p.Schedule.SumInsuredEUR != 35000 || p.Schedule.VoluntaryExcessEUR != 500 {
		t.Errorf("got %+v", p)
	}
	if _, err := c.Policy(context.Background(), "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown policy: %v", err)
	}
}
