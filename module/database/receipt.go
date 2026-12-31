package database

import (
	"bytes"
	"context"
	"errors"
)

type Key struct{ Account, Tenant, Operation, Intent string }
type Receipt struct{ Fingerprint, Result []byte }
type Receipts interface {
	// Lock must serialize conflicting writers even when no receipt exists.
	Lock(context.Context, *Work, Key) (Receipt, bool, error)
	Save(context.Context, *Work, Key, Receipt) error
}

var ErrConflict = errors.New("idempotency conflict")

func Once(ctx context.Context, w *Work, s Receipts, k Key, fingerprint []byte, run func() ([]byte, error)) ([]byte, error) {
	var result []byte
	err := w.Required(ctx, Options{}, func(c context.Context, w *Work) error {
		var e error
		result, e = once(c, w, s, k, fingerprint, run)
		return e
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
func once(ctx context.Context, w *Work, s Receipts, k Key, fingerprint []byte, run func() ([]byte, error)) ([]byte, error) {
	if k.Intent == "" || k.Operation == "" || len(fingerprint) == 0 {
		return nil, ErrConflict
	}
	old, found, e := s.Lock(ctx, w, k)
	if e != nil {
		return nil, e
	}
	if found {
		if !bytes.Equal(old.Fingerprint, fingerprint) {
			return nil, ErrConflict
		}
		return bytes.Clone(old.Result), nil
	}
	b, e := run()
	if e != nil {
		return nil, e
	}
	if e = s.Save(ctx, w, k, Receipt{bytes.Clone(fingerprint), bytes.Clone(b)}); e != nil {
		return nil, e
	}
	return b, nil
}
