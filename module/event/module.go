package event

import "go.uber.org/fx"

func Module(listeners map[Key][]Listener) fx.Option {
	return fx.Module("event", fx.Provide(func() (*Bus, error) { return New(listeners) }))
}
