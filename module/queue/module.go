package queue

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/module/lifecycle"
	"go.uber.org/fx"
	"time"
)

type Registration struct {
	Key    Key
	Handle Handler
}

// Module starts a bounded set of workers. Stop accepting reservations before draining in-flight work.
func Module(store Store, capacity int, jobs []Registration, required ...Key) fx.Option {
	if capacity < 1 || store == nil {
		return fx.Error(errors.New("invalid worker configuration"))
	}
	return fx.Module("queue", fx.Invoke(func(l fx.Lifecycle, shutdown fx.Shutdowner, options lifecycle.Optional) error {
		group := options.Resolve()
		w := New(store)
		for _, j := range jobs {
			if e := w.RegisterJob(j.Key.Kind, j.Key.Version, j.Handle); e != nil {
				return e
			}
		}
		if e := w.Freeze(required...); e != nil {
			return e
		}
		stop := group.Stopping()
		done := make(chan struct{}, capacity)
		ctx, cancel := context.WithCancel(context.Background())
		reserve, stopReserve := context.WithCancel(ctx)
		group.BeforeDrain(stopReserve)
		loop := func() {
			defer func() {
				if recover() != nil {
					group.Begin()
					shutdown.Shutdown(fx.ExitCode(1))
				}
				done <- struct{}{}
			}()
			for {
				select {
				case <-stop:
					return
				default:
				}
				e := w.once(reserve, ctx)
				if reserve.Err() != nil {
					return
				}
				if ctx.Err() != nil {
					return
				}
				if errors.Is(e, ErrEmpty) {
					select {
					case <-stop:
						return
					case <-time.After(250 * time.Millisecond):
					}
					continue
				}
				if e != nil && !errors.Is(e, ErrLost) {
					group.Begin()
					shutdown.Shutdown(fx.ExitCode(1))
					return
				}
			}
		}
		l.Append(fx.Hook{OnStart: func(context.Context) error {
			for range capacity {
				go loop()
			}
			return nil
		}, OnStop: func(c context.Context) error {
			until := group.Begin()
			defer cancel()
			timer := time.AfterFunc(time.Until(until), cancel)
			defer timer.Stop()
			for range capacity {
				select {
				case <-done:
				case <-c.Done():
					return c.Err()
				}
			}
			return nil
		}})
		return nil
	}))
}
