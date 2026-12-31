package queue

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/module/database"
	"testing"
	"time"
)

type store struct {
	job      Job
	state    string
	lost     bool
	duration time.Duration
}

func (s *store) Reserve(context.Context) (Job, error) { return s.job, nil }
func (s *store) Renew(context.Context, Job) error     { return nil }
func (s *store) Finish(c context.Context, j Job, status string, d time.Duration, a database.Action) error {
	if s.lost {
		return ErrLost
	}
	s.state = status
	s.duration = d
	return nil
}
func TestWorker(t *testing.T) {
	s := &store{job: Job{Kind: "mail", Version: 1, Attempt: 1}}
	w := New(s)
	var err error
	h := func(ctx context.Context, j Job) (database.Action, error) {
		return func(context.Context, *database.Work) error { return nil }, err
	}
	if w.RegisterJob("mail", 1, h) != nil || w.RegisterJob("mail", 1, h) == nil || w.Freeze(Key{"mail", 1}) != nil || w.RegisterJob("other", 1, h) == nil {
		t.Fatal("registration")
	}
	check := func(want string) {
		t.Helper()
		s.state = ""
		if e := w.Once(t.Context()); e != nil || s.state != want {
			t.Fatal(s.state, e)
		}
	}
	check("completed")
	s.lost = true
	if !errors.Is(w.Once(t.Context()), ErrLost) {
		t.Fatal("lost lease")
	}
	s.lost = false
	err = errors.New("temporary")
	check("retry_wait")
	if s.duration < time.Second || s.duration > 1250*time.Millisecond {
		t.Fatal(s.duration)
	}
	s.job.Attempt = 5
	check("quarantined")
	s.job.Attempt = 1
	s.job.Version = 2
	check("quarantined")
}
