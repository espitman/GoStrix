package database

import (
	"context"
	"errors"
	"testing"
)

type fake struct {
	commits, rollbacks int
	err                error
}

func (f *fake) Commit(context.Context) error   { f.commits++; return f.err }
func (f *fake) Rollback(context.Context) error { f.rollbacks++; return nil }
func TestUnit(t *testing.T) {
	for _, mode := range []string{"nested", "cancel", "unknown", "success", "panic"} {
		t.Run(mode, func(t *testing.T) {
			f := &fake{}
			u := Unit{Begin: func(context.Context, Options) (Tx, error) { return f, nil }}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var ref *Work
			defer func() {
				v := recover()
				if (mode == "panic") != (v != nil) {
					t.Fatal(v)
				}
				if _, e := ref.Transaction(); !errors.Is(e, ErrClosed) {
					t.Fatal(e)
				}
				if f.commits+f.rollbacks != 1 {
					t.Fatal(f)
				}
			}()
			e := u.Within(ctx, Options{}, func(c context.Context, w *Work) error {
				ref = w
				switch mode {
				case "panic":
					panic(1)
				case "nested":
					w.Required(c, Options{}, func(context.Context, *Work) error { return errors.New("rollback") })
				case "cancel":
					cancel()
				case "unknown":
					f.err = errors.New("transport")
				}
				return nil
			})
			if (mode == "success") != (e == nil) || mode == "unknown" && !errors.Is(e, ErrUnknown) || mode != "unknown" && mode != "success" && f.commits > 0 {
				t.Fatal(e, f)
			}
		})
	}
}
