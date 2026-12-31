package gostrix

import (
	"github.com/espitman/GoStrix/module/lifecycle"
	logs "github.com/espitman/GoStrix/module/logger/slog"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"log/slog"
	"time"
)

func New(opts ...fx.Option) (*fx.App, error) {
	opts = append(opts, fx.Invoke(lifecycle.Install))
	app := fx.New(append([]fx.Option{fx.Provide(lifecycle.New), fx.StartTimeout(30 * time.Second), fx.StopTimeout(30 * time.Second), fx.WithLogger(func() fxevent.Logger { return logs.Fx(slog.Default()) })}, opts...)...)
	if err := app.Err(); err != nil {
		return nil, err
	}
	return app, nil
}
