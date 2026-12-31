package health

import (
	"go.uber.org/fx"
	"slices"
)

func Module(checks ...Checker) fx.Option {
	return fx.Module("health", fx.Provide(func() *State { return &State{Checks: slices.Clone(checks)} }))
}
