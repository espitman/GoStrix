package router

import (
	"context"
	reqctx "github.com/espitman/GoStrix/common/context"
	"github.com/espitman/GoStrix/common/exception"
	"github.com/espitman/GoStrix/common/interceptor"
	"sync/atomic"
)

// Wrap in reverse order. A continuation is valid only for the active call.
// The child must retain the sealed identity and may only shorten the deadline.
func wrap(scope *reqctx.Scope, a interceptor.Interceptor, inner interceptor.Next) interceptor.Next {
	return func(parent context.Context) (interceptor.Result, error) {
		var state atomic.Int32
		defer state.Store(2)
		var failure error
		result, err := a.Around(parent, scope, func(child context.Context) (res interceptor.Result, e error) {
			if !state.CompareAndSwap(0, 1) {
				return res, exception.HTTP(500)
			}
			defer func() { failure = e; state.Store(2) }()
			if child == nil || !scope.Owns(child) {
				return res, exception.HTTP(500)
			}
			d, ok := child.Deadline()
			limit, bounded := parent.Deadline()
			if bounded && (!ok || d.After(limit)) {
				return res, exception.HTTP(500)
			}
			if parent.Err() != nil {
				return res, parent.Err()
			}
			if child.Err() != nil {
				return res, child.Err()
			}
			c, cancel := context.WithCancel(child)
			defer cancel()
			stop := context.AfterFunc(parent, cancel)
			defer stop()
			return inner(c)
		})
		if state.Load() == 2 && failure != nil {
			return interceptor.Result{}, failure
		}
		if state.Load() != 2 && err == nil {
			return interceptor.Result{}, exception.HTTP(500)
		}
		return result, err
	}
}
