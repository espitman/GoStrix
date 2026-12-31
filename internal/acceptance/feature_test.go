package acceptance_test

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix"
	reqctx "github.com/espitman/GoStrix/common/context"
	"github.com/espitman/GoStrix/common/exception"
	"github.com/espitman/GoStrix/common/guard"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents"
	"github.com/espitman/GoStrix/examples/catalog/modules/exports"
	"github.com/espitman/GoStrix/module/database"
	pg "github.com/espitman/GoStrix/module/database/postgres"
	"github.com/espitman/GoStrix/module/queue"
	jobs "github.com/espitman/GoStrix/module/queue/postgres"
	"github.com/espitman/GoStrix/router"
	"github.com/espitman/GoStrix/router/chi"
	"github.com/espitman/GoStrix/testkit"
	"go.uber.org/fx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestK21OptionalExports(t *testing.T) {
	ctx, p := local(t)
	s := jobs.Store{Pool: p}
	for _, enabled := range []bool{false, true, false} {
		trace := new(testkit.Trace)
		r := router.New(chi.New(), router.Policies{})
		r.Logger = trace
		ready, allowed := false, false
		r.QueueReady = func() bool { return ready }
		worker := queue.New(s)
		options := []fx.Option{fx.NopLogger, fx.Supply(r, worker), documents.Module(nil)}
		if enabled {
			opts := exports.Options{Now: time.Now, Unit: pg.NewUnit(p), Store: s, Receipts: pg.Receipts{},
				Auth: guard.Func(func(c context.Context, scope *reqctx.Scope) error {
					if router.Header(c, "Authorization") != "approved" {
						return exception.HTTP(401)
					}
					return scope.Identify(reqctx.Principal{Kind: "user", AccountID: "reader", TenantID: "library", Permissions: []string{"exports.create"}})
				}),
				Authorize: func(c context.Context, w *database.Work, account, tenant, doc string) error {
					if !allowed || account != "reader" || tenant != "library" {
						return exception.HTTP(403)
					}
					return nil
				},
				Process: func(c context.Context, w *database.Work, account, tenant, doc string) error {
					if doc != "Design" {
						return errors.New("wrong document")
					}
					return effect(c, w)
				}}
			options = append(options, exports.Module(opts))
		}
		app, e := gostrix.New(options...)
		if e != nil {
			t.Fatal(e)
		}
		h, e := r.Freeze()
		if e != nil {
			t.Fatal(e)
		}
		if worker.Registered(queue.Key{Kind: "catalog/" + exports.Kind, Version: 1}) != enabled {
			t.Fatal("consumer registration mismatch")
		}
		if e = worker.Freeze(); e != nil {
			t.Fatal(e)
		}
		if e = app.Start(ctx); e != nil {
			t.Fatal(e)
		}
		if w := testkit.Request(h, "GET", "/v1/documents?limit=1", ""); w.Code != 200 || w.Body.String() != `["Design"]` {
			t.Fatal(w.Code)
		}
		request := func(doc string, want int) string {
			t.Helper()
			q := httptest.NewRequest(http.MethodPost, "/v1/exports", strings.NewReader(`{"document":"`+doc+`"}`))
			q.Header.Set("Idempotency-Key", "one")
			q.Header.Set("Authorization", "approved")
			q.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, q)
			if w.Code != want {
				t.Fatal(w.Code, w.Body.String())
			}
			return w.Body.String()
		}
		if enabled {
			request("Design", 503)
			ready = true
			request("Design", 403)
			allowed = true
			response := request("Design", 202)
			if response != request("Design", 202) {
				t.Fatal("unstable receipt")
			}
			request("Architecture", 409)
			allowed = false
			request("Design", 403)
			allowed = true
			count(t, ctx, p, 0)
			if e = worker.Once(ctx); e != nil {
				t.Fatal(e)
			}
			count(t, ctx, p, 1)
			entries := trace.Entries()
			if len(entries) != 7 || entries[3].Operation != "exports.create" || entries[3].Status != 202 || entries[3].Attempt == "" {
				t.Fatal(entries)
			}
		} else {
			request("Design", 404)
			if worker.RegisterJob("catalog/"+exports.Kind, 1, nil) == nil {
				t.Fatal("late registration")
			}
		}
		if !errors.Is(worker.Once(ctx), queue.ErrEmpty) {
			t.Fatal("unexpected extra job")
		}
		if e = app.Stop(ctx); e != nil {
			t.Fatal(e)
		}
	}
}
