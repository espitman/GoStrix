package event

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/module/database"
	"slices"
	"time"
)

type Event struct {
	ID, Type, Producer, CorrelationID, TenantID, CausationID string
	Version                                                  int
	Revision                                                 int64
	OccurredAt                                               time.Time
	Payload                                                  []byte
}
type Listener struct {
	Name   string
	Handle func(context.Context, *database.Work, Event) error
}
type Key struct {
	Type    string
	Version int
}
type Bus struct{ listeners map[Key][]Listener }

func New(listeners map[Key][]Listener) (*Bus, error) {
	b := &Bus{map[Key][]Listener{}}
	for k, list := range listeners {
		seen := map[string]bool{}
		for _, l := range list {
			if l.Name == "" || seen[l.Name] || l.Handle == nil || k.Type == "" || k.Version < 1 {
				return nil, errors.New("invalid listener")
			}
			seen[l.Name] = true
		}
		b.listeners[k] = slices.Clone(list)
	}
	return b, nil
}

type chain struct{}

func (b *Bus) PublishSync(ctx context.Context, w *database.Work, e Event) error {
	return w.Required(ctx, database.Options{}, func(ctx context.Context, w *database.Work) error {
		path, _ := ctx.Value(chain{}).([]string)
		ls := b.listeners[Key{e.Type, e.Version}]
		if len(ls) == 0 || slices.Contains(path, e.Type) {
			return errors.New("unknown or recursive event")
		}
		ctx = context.WithValue(ctx, chain{}, append(path, e.Type))
		for _, l := range ls {
			x := e
			x.Payload = slices.Clone(e.Payload)
			if err := l.Handle(ctx, w, x); err != nil {
				return err
			}
		}
		return nil
	})
}
