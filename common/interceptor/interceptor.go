package interceptor

import (
	"context"
	reqctx "github.com/espitman/GoStrix/common/context"
	"net/http"
)

type Result struct {
	Status  int
	Headers http.Header
	Body    any
}
type Next func(context.Context) (Result, error)
type Interceptor interface {
	Around(context.Context, *reqctx.Scope, Next) (Result, error)
}
type Func func(context.Context, *reqctx.Scope, Next) (Result, error)

func (f Func) Around(c context.Context, s *reqctx.Scope, n Next) (Result, error) { return f(c, s, n) }
