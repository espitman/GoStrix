package database

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"
)

type Options struct {
	Isolation       string
	ReadOnly, Retry bool
}
type Tx interface {
	Commit(context.Context) error
	Rollback(context.Context) error
}
type Begin func(context.Context, Options) (Tx, error)
type Unit struct{ Begin Begin }
type Work struct {
	tx     Tx
	opts   Options
	failed error
	closed bool
}
type Action func(context.Context, *Work) error

var ErrClosed = errors.New("inactive unit of work")
var ErrUnknown = errors.New("unknown commit result")
var ErrUnavailable = errors.New("retry limit reached")

func (w *Work) Transaction() (Tx, error) {
	if w.closed {
		return nil, ErrClosed
	}
	if w.failed != nil {
		return nil, w.failed
	}
	return w.tx, nil
}
func (w *Work) Required(ctx context.Context, o Options, a Action) error {
	if _, e := w.Transaction(); e != nil {
		return e
	}
	if o.Isolation != "" && o.Isolation != w.opts.Isolation || w.opts.ReadOnly && !o.ReadOnly {
		w.failed = errors.New("incompatible nested transaction")
	} else if e := a(ctx, w); e != nil {
		w.failed = e
	}
	return w.failed
}
func retryable(e error) bool {
	var x interface{ SQLState() string }
	return errors.As(e, &x) && (x.SQLState() == "40001" || x.SQLState() == "40P01")
}
func (u Unit) Within(ctx context.Context, o Options, a Action) error {
	for n := 0; ; n++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := u.attempt(ctx, o, a)
		if !o.Retry || !retryable(err) {
			return err
		}
		if n == 2 {
			return errors.Join(ErrUnavailable, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(rand.N((25 * time.Millisecond) << n)):
		}
	}
}
func (u Unit) attempt(ctx context.Context, o Options, a Action) error {
	tx, e := u.Begin(ctx, o)
	if e != nil {
		return e
	}
	w := &Work{tx: tx, opts: o}
	defer func() {
		if !w.closed {
			w.closed = true
			c, end := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer end()
			tx.Rollback(c)
		}
	}()
	if e = w.Required(ctx, o, a); e != nil {
		return e
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	w.closed = true
	e = tx.Commit(ctx)
	if e != nil && !retryable(e) {
		return errors.Join(ErrUnknown, e)
	}
	return e
}
