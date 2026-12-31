package acceptance_test

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix"
	"github.com/espitman/GoStrix/module/database"
	"github.com/espitman/GoStrix/module/lifecycle"
	"github.com/espitman/GoStrix/module/queue"
	"go.uber.org/fx"
	"sync/atomic"
	"testing"
	"time"
)

type activeStore struct {
	reservations atomic.Int32
	finished     atomic.Bool
}

func (s *activeStore) Reserve(ctx context.Context) (queue.Job, error) {
	if s.reservations.Add(1) != 1 {
		return queue.Job{}, queue.ErrEmpty
	}
	return queue.Job{Kind: "work", Version: 1, Attempt: 1}, nil
}
func (*activeStore) Renew(context.Context, queue.Job) error { return nil }
func (s *activeStore) Finish(_ context.Context, _ queue.Job, state string, _ time.Duration, _ database.Action) error {
	s.finished.Store(state == "completed")
	return nil
}
func TestK08QueueDrain(t *testing.T) {
	s := new(activeStore)
	entered := make(chan struct{})
	release := make(chan struct{})
	var group *lifecycle.Group
	job := queue.Registration{Key: queue.Key{Kind: "work", Version: 1}, Handle: func(c context.Context, _ queue.Job) (database.Action, error) {
		close(entered)
		select {
		case <-release:
			return func(context.Context, *database.Work) error { return nil }, nil
		case <-c.Done():
			return nil, c.Err()
		}
	}}
	app, e := gostrix.New(fx.NopLogger, queue.Module(s, 1, []queue.Registration{job}, job.Key), fx.Invoke(func(g *lifecycle.Group, l fx.Lifecycle) {
		group = g
		l.Append(fx.Hook{OnStop: func(ctx context.Context) error {
			select {
			case <-g.Stopping():
				close(release)
				return nil
			default:
				return errors.New("admission still open")
			}
		}})
	}))
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if e = app.Start(ctx); e != nil {
		t.Fatal(e)
	}
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if e = app.Stop(ctx); e != nil {
		t.Fatal(e)
	}
	if !s.finished.Load() || s.reservations.Load() != 1 || group.Begin() != group.Begin() {
		t.Fatal("incorrect drain")
	}
}
