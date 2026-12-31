package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/espitman/GoStrix/module/database"
	"github.com/espitman/GoStrix/module/event"
	"github.com/espitman/GoStrix/module/queue"
	"strings"
)

type Writer interface {
	Enqueue(context.Context, *database.Work, queue.Job) error
}
type Inbox interface {
	Claim(context.Context, *database.Work, string, string) (bool, error)
}
type Publisher struct {
	Store     Writer
	Receivers map[event.Key][]string
}

func (p Publisher) Emit(ctx context.Context, w *database.Work, e event.Event, stream string) error {
	return w.Required(ctx, database.Options{}, func(ctx context.Context, w *database.Work) error {
		rs := p.Receivers[event.Key{Type: e.Type, Version: e.Version}]
		if p.Store == nil || e.Type == "" || e.Version < 1 || len(rs) == 0 || e.ID == "" || e.OccurredAt.IsZero() {
			return errors.New("invalid event or destination")
		}
		seen := map[string]bool{}
		for _, name := range rs {
			if name == "" || strings.Contains(name, "/") || seen[name] {
				return errors.New("invalid or duplicate receiver")
			}
			seen[name] = true
		}
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		for _, r := range rs {
			k := ""
			if stream != "" {
				k = r + "/" + stream
			}
			if err = p.Store.Enqueue(ctx, w, queue.Job{ID: r + "/" + e.ID, Kind: r + "/" + e.Type, Version: e.Version, Payload: b, DueAt: e.OccurredAt, SequenceKey: k, SequenceNo: e.Revision}); err != nil {
				return err
			}
		}
		return nil
	})
}
func Consumer(in Inbox, l event.Listener) queue.Handler {
	return func(ctx context.Context, j queue.Job) (database.Action, error) {
		var e event.Event
		if in == nil || l.Handle == nil || l.Name == "" || json.Unmarshal(j.Payload, &e) != nil || e.ID == "" || e.Type == "" || e.OccurredAt.IsZero() || e.Version < 1 || j.ID != l.Name+"/"+e.ID || e.Version != j.Version || j.Kind != l.Name+"/"+e.Type {
			return nil, queue.Permanent
		}
		return func(ctx context.Context, w *database.Work) error {
			ok, err := in.Claim(ctx, w, l.Name, e.ID)
			if err != nil || !ok {
				return err
			}
			return l.Handle(ctx, w, e)
		}, nil
	}
}
