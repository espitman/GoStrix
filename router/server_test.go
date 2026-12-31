package router_test

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix"
	"github.com/espitman/GoStrix/module/health"
	"github.com/espitman/GoStrix/module/lifecycle"
	"github.com/espitman/GoStrix/router"
	"go.uber.org/fx"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestK08DrainAndRestart(t *testing.T) {
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := l.Addr().String()
	l.Close()
	for _, forced := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
		defer cancel()
		entered, release, left := make(chan struct{}), make(chan struct{}), make(chan struct{})
		state := new(health.State)
		var group *lifecycle.Group
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(entered)
			defer close(left)
			select {
			case <-release:
				io.WriteString(w, "ok")
			case <-r.Context().Done():
			}
		})
		a, e := gostrix.New(fx.NopLogger, fx.Invoke(func(l fx.Lifecycle, s fx.Shutdowner, g *lifecycle.Group) {
			group = g
			if forced {
				g.Budget = 30 * time.Millisecond
			}
			router.Serve(l, s, addr, h, state, g)
		}))
		if e != nil {
			t.Fatal(e)
		}
		if e = a.Start(ctx); e != nil {
			t.Fatal(e)
		}
		finished := make(chan error, 1)
		go func() {
			res, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://" + addr)
			if err == nil {
				defer res.Body.Close()
				b, _ := io.ReadAll(res.Body)
				if string(b) != "ok" {
					err = errors.New("lost result")
				}
			}
			finished <- err
		}()
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		stopped := make(chan error, 1)
		go func() { stopped <- a.Stop(ctx) }()
		select {
		case <-group.Stopping():
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		if !forced {
			close(release)
		}
		e = <-stopped
		if forced != errors.Is(e, context.DeadlineExceeded) {
			t.Fatal(forced, e)
		}
		if ready, _ := state.Status(ctx); ready {
			t.Fatal("ready after stop")
		}
		select {
		case <-left:
		default:
			t.Fatal("handler still running")
		}
		if err := <-finished; !forced && err != nil {
			t.Fatal(err)
		}
	}
}
