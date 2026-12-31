package gostrix_test

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix"
	"github.com/espitman/GoStrix/module"
	"go.uber.org/fx"
	"testing"
)

func TestIsolation(t *testing.T) {
	running := 0
	makeApp := func(fail bool) *fx.App {
		a, e := gostrix.New(fx.NopLogger, fx.Invoke(func(l fx.Lifecycle) {
			l.Append(fx.Hook{OnStart: func(context.Context) error { running++; return nil }, OnStop: func(context.Context) error { running--; return nil }})
			if fail {
				l.Append(fx.Hook{OnStart: func(context.Context) error { return errors.New("failed") }})
			}
		}))
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	a, b := makeApp(false), makeApp(false)
	ctx := t.Context()
	if a.Start(ctx) != nil || b.Start(ctx) != nil || makeApp(true).Start(ctx) == nil || running != 2 {
		t.Fatal(running)
	}
	if a.Stop(ctx) != nil || running != 1 || b.Stop(ctx) != nil || running != 0 {
		t.Fatal(running)
	}
	d := module.Definition{Name: "x"}
	if _, e := gostrix.New(fx.NopLogger, module.Register(d, d)); e == nil {
		t.Fatal("duplicate registration")
	}
}
