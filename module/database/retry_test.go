package database

import (
	"context"
	"errors"
	"testing"
)

type sqlFailure string

func (e sqlFailure) Error() string    { return string(e) }
func (e sqlFailure) SQLState() string { return string(e) }
func TestK15RetryBudget(t *testing.T) {
	for _, tc := range []struct {
		state    sqlFailure
		retry    bool
		attempts int
	}{{"40001", true, 3}, {"40P01", true, 3}, {"23505", true, 1}, {"40001", false, 1}} {
		var txs []*fake
		u := Unit{Begin: func(context.Context, Options) (Tx, error) { f := new(fake); txs = append(txs, f); return f, nil }}
		e := u.Within(t.Context(), Options{Retry: tc.retry}, func(c context.Context, w *Work) error { return tc.state })
		if len(txs) != tc.attempts || !errors.Is(e, tc.state) || errors.Is(e, ErrUnavailable) != (tc.attempts == 3) {
			t.Fatal(tc, e, len(txs))
		}
		for _, f := range txs {
			if f.commits != 0 || f.rollbacks != 1 {
				t.Fatal(f)
			}
		}
	}
}
func TestK16IgnoredFailureRollsBack(t *testing.T) {
	f := new(fake)
	u := Unit{Begin: func(context.Context, Options) (Tx, error) { return f, nil }}
	e := u.Within(t.Context(), Options{}, func(c context.Context, w *Work) error {
		_, _ = Once(c, w, receipts{}, Key{Operation: "op", Intent: "one"}, []byte("payload"), func() ([]byte, error) { return nil, context.Canceled })
		return nil
	})
	if !errors.Is(e, context.Canceled) || f.rollbacks != 1 || f.commits != 0 {
		t.Fatal(e, f)
	}
}
