package testkit

import (
	"context"
	"slices"
	"sync"
)

type Entry struct {
	Operation, Attempt string
	Status             int
}
type Trace struct {
	mu      sync.Mutex
	entries []Entry
	changed chan struct{}
}

func (t *Trace) Record(_ context.Context, op, id string, status int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.entries = append(t.entries, Entry{op, id, status})
	if t.changed != nil {
		close(t.changed)
		t.changed = nil
	}
}
func (t *Trace) Entries() []Entry { t.mu.Lock(); defer t.mu.Unlock(); return slices.Clone(t.entries) }
func (t *Trace) Wait(ctx context.Context, n int) error {
	for {
		t.mu.Lock()
		if len(t.entries) >= n {
			t.mu.Unlock()
			return nil
		}
		if t.changed == nil {
			t.changed = make(chan struct{})
		}
		ch := t.changed
		t.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ch:
		}
	}
}
