package scheduler

import (
	"context"
	"errors"
	"time"
)

type Task struct {
	Name     string
	Due      time.Time
	Interval time.Duration
	CatchUp  bool
}
type Scheduler struct {
	Now     func() time.Time
	Enqueue func(context.Context, string, time.Time) error
}

func (s Scheduler) Tick(ctx context.Context, t *Task) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if t.Interval <= 0 || t.Name == "" || t.Due.IsZero() {
		return errors.New("invalid schedule")
	}
	now := s.Now()
	if t.Due.After(now) {
		return nil
	}
	if e := s.Enqueue(ctx, t.Name, t.Due); e != nil {
		return e
	}
	t.Due = t.Due.Add(t.Interval)
	if !t.CatchUp && !t.Due.After(now) {
		t.Due = now.Add(t.Interval - now.Sub(t.Due)%t.Interval)
	}
	return nil
}
