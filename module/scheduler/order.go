package scheduler

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"
)

func validate(tasks []Task) error {
	seen := map[string]bool{}
	for _, task := range tasks {
		if task.Name == "" || task.Interval <= 0 || task.Due.IsZero() || seen[task.Name] {
			return errors.New("invalid or duplicate scheduled task")
		}
		seen[task.Name] = true
	}
	return nil
}

// Dispatch makes one pass in deadline order, breaking ties by name. The caller
// owns the task slice. A failed enqueue leaves that deadline eligible for retry.
func (s Scheduler) Dispatch(ctx context.Context, tasks []Task) error {
	if e := validate(tasks); e != nil {
		return e
	}
	slices.SortStableFunc(tasks, func(a, b Task) int {
		if n := a.Due.Compare(b.Due); n != 0 {
			return n
		}
		return cmp.Compare(a.Name, b.Name)
	})
	now := s.Now()
	s.Now = func() time.Time { return now }
	for i := range tasks {
		if e := s.Tick(ctx, &tasks[i]); e != nil {
			return e
		}
	}
	return nil
}
