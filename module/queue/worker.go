package queue

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/module/database"
	"math/rand/v2"
	"time"
)

type Job struct {
	ID, Kind, AttemptID, SequenceKey string
	Version, Attempt                 int
	SequenceNo                       int64
	DueAt, LeaseUntil                time.Time
	Payload                          []byte
}
type Store interface {
	Reserve(context.Context) (Job, error)
	Renew(context.Context, Job) error
	Finish(context.Context, Job, string, time.Duration, database.Action) error
}

var ErrEmpty = errors.New("queue empty")
var ErrLost = errors.New("lease lost")
var Permanent = errors.New("permanent failure")

type Key struct {
	Kind    string
	Version int
}
type Handler func(context.Context, Job) (database.Action, error)
type Worker struct {
	store          Store
	handlers       map[Key]Handler
	frozen         bool
	renewEvery     time.Duration
	AttemptTimeout time.Duration
}

func New(s Store) *Worker {
	return &Worker{store: s, handlers: map[Key]Handler{}, renewEvery: 10 * time.Second, AttemptTimeout: 5 * time.Minute}
}
func (w *Worker) RegisterJob(kind string, v int, h Handler) error {
	k := Key{kind, v}
	if w.frozen || kind == "" || v < 1 || h == nil || w.handlers[k] != nil {
		return errors.New("invalid job registration")
	}
	w.handlers[k] = h
	return nil
}
func (w *Worker) Freeze(required ...Key) error {
	if w.frozen || w.store == nil || w.AttemptTimeout <= 0 {
		return errors.New("invalid worker or already frozen")
	}
	for _, k := range required {
		if w.handlers[k] == nil {
			return errors.New("missing job handler")
		}
	}
	w.frozen = true
	return nil
}
func (w *Worker) Registered(k Key) bool          { return w.handlers[k] != nil }
func (w *Worker) Once(ctx context.Context) error { return w.once(ctx, ctx) }
func (w *Worker) once(reserve, ctx context.Context) error {
	if !w.frozen {
		return errors.New("registration still open")
	}
	j, e := w.store.Reserve(reserve)
	if e != nil {
		return e
	}
	if j.Attempt < 1 || j.Attempt > 5 {
		return errors.New("invalid lease attempt")
	}
	c, cancel := context.WithTimeoutCause(ctx, w.AttemptTimeout, context.DeadlineExceeded)
	defer cancel()
	work, lose := context.WithCancelCause(c)
	defer lose(nil)
	done := make(chan struct{})
	stopRenew := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if recover() != nil {
				lose(ErrLost)
			}
		}()
		tick := time.NewTicker(w.renewEvery)
		defer tick.Stop()
		for {
			select {
			case <-work.Done():
				return
			case <-stopRenew:
				return
			case <-tick.C:
				renewCtx, end := context.WithTimeout(work, 5*time.Second)
				err := w.store.Renew(renewCtx, j)
				end()
				if err != nil {
					lose(ErrLost)
					return
				}
			}
		}
	}()
	action, e := prepare(work, w.handlers[Key{j.Kind, j.Version}], j)
	close(stopRenew)
	<-done
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(context.Cause(work), ErrLost) {
		return ErrLost
	}
	if work.Err() != nil {
		e = work.Err()
	}
	finishCtx, end := context.WithTimeout(ctx, 10*time.Second)
	defer end()
	if e == nil && action != nil {
		e = w.store.Finish(work, j, "completed", 0, func(c context.Context, work *database.Work) (err error) {
			defer func() {
				if recover() != nil {
					err = errors.New("job action panic")
				}
			}()
			return action(c, work)
		})
		if e == nil || errors.Is(e, ErrLost) || errors.Is(e, database.ErrUnknown) {
			return e
		}
	}
	if e == nil || errors.Is(e, Permanent) || j.Attempt >= 5 {
		return w.store.Finish(finishCtx, j, "quarantined", 0, nil)
	}
	d := time.Second << (j.Attempt - 1)
	return w.store.Finish(finishCtx, j, "retry_wait", d+rand.N(d/4), nil)
}
func prepare(ctx context.Context, h Handler, j Job) (a database.Action, e error) {
	defer func() {
		if recover() != nil {
			e = errors.New("handler panic")
		}
	}()
	if h == nil {
		return nil, Permanent
	}
	return h(ctx, j)
}
func (w *Worker) Run(ctx context.Context) error {
	for {
		e := w.Once(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(e, ErrEmpty) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
			continue
		}
		if e != nil && !errors.Is(e, ErrLost) {
			return e
		}
	}
}
