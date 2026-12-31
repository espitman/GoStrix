package scheduler

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestK17OrderingAndCatchUp(t *testing.T) {
	now := time.Unix(100, 0)
	var calls []string
	s := Scheduler{Now: func() time.Time { return now }, Enqueue: func(c context.Context, n string, d time.Time) error {
		calls = append(calls, n)
		if n == "fail" {
			return errors.New("offline")
		}
		return nil
	}}
	tasks := []Task{{"z", now, time.Second, false}, {"a", now, time.Second, false}, {"earlier", now.Add(-4 * time.Second), time.Second, true}, {"later", now.Add(time.Second), time.Second, false}}
	if e := s.Dispatch(t.Context(), tasks); e != nil || !slices.Equal(calls, []string{"earlier", "a", "z"}) || !tasks[0].Due.Equal(now.Add(-3*time.Second)) {
		t.Fatal(e, calls, tasks)
	}
	bad := Task{"fail", now, time.Second, false}
	if s.Tick(t.Context(), &bad) == nil || bad.Due != now {
		t.Fatal("failed submit advanced deadline")
	}
	if s.Dispatch(t.Context(), []Task{bad, bad}) == nil {
		t.Fatal("duplicate")
	}
}
