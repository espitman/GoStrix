package scheduler

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/module/lifecycle"
	"go.uber.org/fx"
	"slices"
	"time"
)

func Module(s Scheduler, interval time.Duration, tasks ...Task) fx.Option {
	if interval <= 0 || s.Now == nil || s.Enqueue == nil {
		return fx.Error(errors.New("invalid scheduler"))
	}
	if e := validate(tasks); e != nil {
		return fx.Error(e)
	}
	return fx.Module("scheduler", fx.Invoke(func(l fx.Lifecycle, shutdown fx.Shutdowner, options lifecycle.Optional) {
		group := options.Resolve()
		jobs := slices.Clone(tasks)
		done := make(chan struct{})
		ctx, cancel := context.WithCancel(context.Background())
		group.BeforeDrain(cancel)
		l.Append(fx.Hook{OnStart: func(context.Context) error {
			go func() {
				defer close(done)
				defer func() {
					if recover() != nil {
						group.Begin()
						shutdown.Shutdown(fx.ExitCode(1))
					}
				}()
				tick := time.NewTicker(interval)
				defer tick.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-tick.C:
						if e := s.Dispatch(ctx, jobs); e != nil {
							if ctx.Err() == nil {
								group.Begin()
								shutdown.Shutdown(fx.ExitCode(1))
							}
							return
						}
					}
				}
			}()
			return nil
		}, OnStop: func(c context.Context) error {
			cancel()
			select {
			case <-done:
				return nil
			case <-c.Done():
				return c.Err()
			}
		}})
	}))
}
