package logger

import (
	"context"
	"go.uber.org/fx"
)

type Logger interface {
	Record(ctx context.Context, operation, attempt string, status int)
}

func Module(l Logger) fx.Option { return fx.Supply(fx.Annotate(l, fx.As(new(Logger)))) }
