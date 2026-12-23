package claims

import (
	"context"
	"errors"
	"testing"
)

type memStore struct{ bodies map[string][]byte }

func (m *memStore) Submit(_ context.Context, id string, body []byte) error {
	if _, ok := m.bodies[id]; !ok {
		m.bodies[id] = body
	}
	return nil
}

func (m *memStore) Lookup(_ context.Context, id string) (Status, Answer, error) {
	if _, ok := m.bodies[id]; !ok {
		return "", Answer{}, ErrNotFound
	}
	return Pending, Answer{}, nil
}

func TestSubmit(t *testing.T) {
	store := &memStore{bodies: map[string][]byte{}}
	svc := NewService(store)
	ctx := context.Background()
	for name, tc := range map[string]struct {
		key, body string
		err       error
	}{
		"a claim":          {"c1", `{"id": "c1", "amount_eur": 100}`, nil},
		"sent again":       {"c1", `{"id": "c1", "amount_eur": 100}`, nil},
		"not JSON":         {"c2", `{`, ErrInvalid},
		"no key":           {"", `{"id": "c3"}`, ErrInvalid},
		"key isn't the id": {"c4", `{"id": "c5"}`, ErrInvalid},
	} {
		if err := svc.Submit(ctx, tc.key, []byte(tc.body)); !errors.Is(err, tc.err) {
			t.Errorf("%s: %v, want %v", name, err, tc.err)
		}
	}
	if len(store.bodies) != 1 {
		t.Errorf("stored %d claims, want 1", len(store.bodies))
	}
}
