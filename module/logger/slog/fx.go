package slog

import (
	"context"
	"go.uber.org/fx/fxevent"
	"log/slog"
)

// Fx drops arbitrary error strings, stack traces and constructor arguments.
// Failure details can contain connection URLs supplied by external providers.
func Fx(l *slog.Logger) fxevent.Logger {
	return &fxevent.SlogLogger{Logger: slog.New(safeHandler{l.Handler()})}
}

type safeHandler struct{ slog.Handler }

func (h safeHandler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "module", "function", "callee", "runtime", "signal":
			clean.AddAttrs(a)
		}
		return true
	})
	return h.Handler.Handle(ctx, clean)
}
