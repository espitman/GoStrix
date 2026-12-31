package event

import (
	"context"
	"slices"
	"sync/atomic"
)

// Notifications is a bounded best-effort channel for optional post-commit work.
// It is intentionally separate from the transactional bus and the durable outbox.
type Notifications struct {
	pending chan Event
	dropped atomic.Uint64
	failed  atomic.Uint64
}

func NewNotifications(capacity int) *Notifications {
	return &Notifications{pending: make(chan Event, max(1, capacity))}
}
func (n *Notifications) Offer(e Event) bool {
	e.Payload = slices.Clone(e.Payload)
	select {
	case n.pending <- e:
		return true
	default:
		n.dropped.Add(1)
		return false
	}
}
func (n *Notifications) Stats() (dropped, failed uint64) { return n.dropped.Load(), n.failed.Load() }
func (n *Notifications) Run(ctx context.Context, handle func(context.Context, Event) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e := <-n.pending:
			func() {
				defer func() {
					if recover() != nil {
						n.failed.Add(1)
					}
				}()
				if handle(ctx, e) != nil {
					n.failed.Add(1)
				}
			}()
		}
	}
}
