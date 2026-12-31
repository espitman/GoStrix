package queue

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/module/database"
	"testing"
	"time"
)

type losingStore struct{ *store }

func (losingStore) Renew(context.Context, Job) error { return ErrLost }
func TestK18LostRenewal(t *testing.T) {
	s := losingStore{&store{job: Job{Kind: "report", Version: 1, Attempt: 1}}}
	w := New(s)
	w.renewEvery = time.Millisecond
	c, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if e := w.RegisterJob("report", 1, func(ctx context.Context, j Job) (database.Action, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("missing deadline")
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}); e != nil {
		t.Fatal(e)
	}
	if e := w.Freeze(); e != nil {
		t.Fatal(e)
	}
	if e := w.Once(c); !errors.Is(e, ErrLost) || s.state != "" {
		t.Fatal(e, s.state)
	}
}
func TestK18TimeoutAndFreshContext(t *testing.T) {
	s := &store{job: Job{Kind: "report", Version: 1, Attempt: 1}}
	w := New(s)
	w.AttemptTimeout = 10 * time.Millisecond
	var first context.Context
	if e := w.RegisterJob("report", 1, func(ctx context.Context, j Job) (database.Action, error) {
		if first == nil {
			first = ctx
			<-ctx.Done()
			return nil, ctx.Err()
		}
		if ctx == first || ctx.Err() != nil || first.Err() == nil {
			t.Error("reused context")
		}
		return func(context.Context, *database.Work) error { return nil }, nil
	}); e != nil {
		t.Fatal(e)
	}
	if e := w.Freeze(); e != nil {
		t.Fatal(e)
	}
	if e := w.Once(t.Context()); e != nil || s.state != "retry_wait" {
		t.Fatal(e, s.state)
	}
	if e := w.Once(t.Context()); e != nil || s.state != "completed" {
		t.Fatal(e, s.state)
	}
}
