package outbox

import (
	"context"
	"github.com/espitman/GoStrix/module/database"
	"github.com/espitman/GoStrix/module/event"
	"github.com/espitman/GoStrix/module/queue"
	"testing"
	"time"
)

type tx struct{}

func (tx) Commit(context.Context) error   { return nil }
func (tx) Rollback(context.Context) error { return nil }

type memory struct {
	jobs []queue.Job
	seen map[string]bool
}

func (m *memory) Enqueue(_ context.Context, _ *database.Work, j queue.Job) error {
	m.jobs = append(m.jobs, j)
	return nil
}
func (m *memory) Claim(_ context.Context, _ *database.Work, r, id string) (bool, error) {
	key := r + id
	if m.seen[key] {
		return false, nil
	}
	m.seen[key] = true
	return true, nil
}
func TestDelivery(t *testing.T) {
	s := &memory{seen: map[string]bool{}}
	u := database.Unit{Begin: func(context.Context, database.Options) (database.Tx, error) { return tx{}, nil }}
	p := Publisher{s, map[event.Key][]string{{Type: "created", Version: 1}: {"audit", "notify"}}}
	run := func(a database.Action) {
		t.Helper()
		if e := u.Within(t.Context(), database.Options{}, a); e != nil {
			t.Fatal(e)
		}
	}
	run(func(c context.Context, w *database.Work) error {
		return p.Emit(c, w, event.Event{ID: "1", Type: "created", Version: 1, OccurredAt: time.Now(), Revision: 1}, "doc")
	})
	if len(s.jobs) != 2 || s.jobs[0].SequenceKey == s.jobs[1].SequenceKey {
		t.Fatal(s.jobs)
	}
	calls := 0
	h := Consumer(s, event.Listener{Name: "audit", Handle: func(context.Context, *database.Work, event.Event) error { calls++; return nil }})
	for range 2 {
		a, e := h(t.Context(), s.jobs[0])
		if e != nil {
			t.Fatal(e)
		}
		run(a)
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}
