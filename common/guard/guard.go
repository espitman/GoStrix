package guard

import (
	"context"
	reqctx "github.com/espitman/GoStrix/common/context"
)

type Guard interface {
	Check(context.Context, *reqctx.Scope) error
}
type Func func(context.Context, *reqctx.Scope) error

func (f Func) Check(c context.Context, s *reqctx.Scope) error { return f(c, s) }
