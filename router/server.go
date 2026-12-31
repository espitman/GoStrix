package router

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/espitman/GoStrix/module/health"
	"github.com/espitman/GoStrix/module/lifecycle"
	"go.uber.org/fx"
)

// Serve installs the listener after route registration. Use the application group
// to stop admitting requests and jobs together before any component waits.
func Serve(l fx.Lifecycle, stop fx.Shutdowner, addr string, h http.Handler, state *health.State, groups ...*lifecycle.Group) {
	group := lifecycle.New()
	if len(groups) > 0 && groups[0] != nil {
		group = groups[0]
	}
	group.BeforeDrain(func() { state.Ready(false) })
	root, cancel := context.WithCancel(context.Background())
	var mu sync.Mutex
	var active sync.WaitGroup
	closed := false
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		select {
		case <-group.Stopping():
			closed = true
		default:
		}
		if closed {
			mu.Unlock()
			w.WriteHeader(503)
			return
		}
		active.Add(1)
		mu.Unlock()
		defer active.Done()
		h.ServeHTTP(w, r)
	})
	srv := http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, BaseContext: func(net.Listener) context.Context { return root }}
	done := make(chan struct{})
	l.Append(fx.Hook{OnStart: func(ctx context.Context) error {
		ln, e := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
		if e != nil {
			cancel()
			return e
		}
		state.Ready(true)
		go func() {
			defer close(done)
			if e := srv.Serve(ln); e != nil && !errors.Is(e, http.ErrServerClosed) {
				group.Begin()
				stop.Shutdown(fx.ExitCode(1))
			}
		}()
		return nil
	}, OnStop: func(ctx context.Context) error {
		until := group.Begin()
		mu.Lock()
		closed = true
		mu.Unlock()
		drain, end := context.WithDeadline(ctx, until)
		defer end()
		e := srv.Shutdown(drain)
		cancel()
		if e != nil {
			srv.Close()
		}
		joined := make(chan struct{})
		go func() { <-done; active.Wait(); close(joined) }()
		select {
		case <-joined:
			return e
		case <-ctx.Done():
			return errors.Join(e, ctx.Err())
		}
	}})
}
