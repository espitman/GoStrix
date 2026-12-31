package slog

import (
	"context"
	"log/slog"
)

type Logger struct{ Log *slog.Logger }

func (l Logger) Record(ctx context.Context, operation, attempt string, status int) {
	l.Log.InfoContext(ctx, "completed", "operation", operation, "attempt", attempt, "status", status)
}
