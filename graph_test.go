package gostrix_test

import (
	"github.com/espitman/GoStrix"
	"github.com/espitman/GoStrix/module"
	"go.uber.org/fx"
	"testing"
)

func TestK04ApplicationScopedNames(t *testing.T) {
	d := module.Definition{Name: "catalog.docs"}
	for range 2 {
		if _, e := gostrix.New(fx.NopLogger, module.Register(d)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := gostrix.New(fx.NopLogger, module.Register(d), module.Register(d)); e == nil {
		t.Fatal("duplicate across separate registrations")
	}
}
func TestK05InvalidGraphs(t *testing.T) {
	type A struct{}
	type B struct{}
	need := fx.Invoke(func(A) {})
	provide := func() A { return A{} }
	for name, opt := range map[string]fx.Option{
		"missing":   fx.Options(),
		"cycle":     fx.Provide(func(B) A { return A{} }, func(A) B { return B{} }),
		"duplicate": fx.Provide(provide, provide),
		"private":   fx.Module("hidden", fx.Provide(provide, fx.Private)),
	} {
		t.Run(name, func(t *testing.T) {
			if fx.ValidateApp(fx.NopLogger, opt, need) == nil {
				t.Fatal("invalid graph accepted")
			}
			if _, e := gostrix.New(fx.NopLogger, opt, need); e == nil {
				t.Fatal("construction accepted")
			}
		})
	}
}
