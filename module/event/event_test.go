package event

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/module/database"
	"testing"
)

type transaction struct{ committed bool }

func (t *transaction) Commit(context.Context) error   { t.committed = true; return nil }
func (t *transaction) Rollback(context.Context) error { return nil }
func TestSyncRollback(t *testing.T) {
	tx := new(transaction)
	u := database.Unit{Begin: func(context.Context, database.Options) (database.Tx, error) { return tx, nil }}
	log := ""
	listener := func(name string) Listener {
		return Listener{Name: name, Handle: func(c context.Context, w *database.Work, e Event) error {
			log += name
			if name == "b" {
				return errors.New("stop")
			}
			return nil
		}}
	}
	b, e := New(map[Key][]Listener{{"example", 1}: {listener("a"), listener("b"), listener("c")}})
	if e != nil {
		t.Fatal(e)
	}
	e = u.Within(t.Context(), database.Options{}, func(c context.Context, w *database.Work) error {
		_ = b.PublishSync(c, w, Event{Type: "example", Version: 1})
		return nil
	})
	if e == nil || tx.committed || log != "ab" {
		t.Fatal(log, e)
	}
}
func TestOverflow(t *testing.T) {
	n := NewNotifications(1)
	if !n.Offer(Event{}) || n.Offer(Event{}) {
		t.Fatal("capacity")
	}
	d, _ := n.Stats()
	if d != 1 {
		t.Fatal(d)
	}
}
