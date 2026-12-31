// Package lifecycle coordinates admission and a shared drain deadline per Fx app.
package lifecycle

import (
	"context"
	"go.uber.org/fx"
	"sync"
	"time"
)

type Group struct {
	Budget    time.Duration
	once      sync.Once
	until     time.Time
	stopping  chan struct{}
	callbacks []func()
}

func New() *Group { return &Group{Budget: 15 * time.Second, stopping: make(chan struct{})} }

// BeforeDrain registers a nonblocking admission hook during application construction.
func (g *Group) BeforeDrain(f func())      { g.callbacks = append(g.callbacks, f) }
func (g *Group) Stopping() <-chan struct{} { return g.stopping }
func (g *Group) Begin() time.Time {
	g.once.Do(func() {
		g.until = time.Now().Add(g.Budget)
		close(g.stopping)
		for _, f := range g.callbacks {
			f()
		}
	})
	return g.until
}

// Install runs after user invokes. Its hook stops admission before other stop hooks wait.
func Install(l fx.Lifecycle, g *Group) {
	l.Append(fx.Hook{OnStop: func(context.Context) error { g.Begin(); return nil }})
}

type Optional struct {
	fx.In
	Group *Group `optional:"true"`
}

func (o Optional) Resolve() *Group {
	if o.Group != nil {
		return o.Group
	}
	return New()
}
