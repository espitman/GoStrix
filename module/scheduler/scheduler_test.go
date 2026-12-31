package scheduler

import (
	"context"
	"github.com/espitman/GoStrix/testkit"
	"testing"
	"time"
)

func TestTick(t *testing.T) {
	c := new(testkit.Clock)
	n := 0
	s := Scheduler{c.Now, func(context.Context, string, time.Time) error { n++; return nil }}
	task := Task{Name: "mail", Due: c.Now().Add(time.Second), Interval: time.Second}
	if s.Tick(t.Context(), &task) != nil || n != 0 {
		t.Fatal(n)
	}
	c.Advance(5 * time.Second)
	if s.Tick(t.Context(), &task) != nil || n != 1 || !task.Due.Equal(c.Now().Add(time.Second)) {
		t.Fatal(task)
	}
}
