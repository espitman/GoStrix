package database

import (
	"context"
	"errors"
	"testing"
)

type receipts map[Key]Receipt

func (s receipts) Lock(_ context.Context, _ *Work, k Key) (Receipt, bool, error) {
	r, ok := s[k]
	return r, ok, nil
}
func (s receipts) Save(_ context.Context, _ *Work, k Key, r Receipt) error { s[k] = r; return nil }
func TestReceipts(t *testing.T) {
	u := Unit{Begin: func(context.Context, Options) (Tx, error) { return &fake{}, nil }}
	s := receipts{}
	key := Key{Account: "a", Operation: "op", Intent: "1"}
	count := 0
	run := func(data string) error {
		return u.Within(t.Context(), Options{}, func(ctx context.Context, w *Work) error {
			_, e := Once(ctx, w, s, key, []byte(data), func() ([]byte, error) { count++; return []byte("ok"), nil })
			return e
		})
	}
	if run("a") != nil || run("a") != nil || !errors.Is(run("b"), ErrConflict) || count != 1 {
		t.Fatal(count)
	}
	key.Tenant = "other"
	if run("b") != nil || count != 2 {
		t.Fatal(count)
	}
}
