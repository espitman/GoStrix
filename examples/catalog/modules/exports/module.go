// Package exports demonstrates a removable, receipt-backed document export feature.
package exports

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/espitman/GoStrix/common/guard"
	"github.com/espitman/GoStrix/examples/catalog/modules/exports/controllers"
	"github.com/espitman/GoStrix/examples/catalog/modules/exports/services"
	"github.com/espitman/GoStrix/examples/catalog/modules/exports/types"
	"github.com/espitman/GoStrix/module/database"
	"github.com/espitman/GoStrix/module/event"
	"github.com/espitman/GoStrix/module/event/outbox"
	"github.com/espitman/GoStrix/module/queue"
	"github.com/espitman/GoStrix/router"
	"go.uber.org/fx"
	"time"
)

const Kind = "export.requested"

type Store interface {
	outbox.Writer
	outbox.Inbox
}
type Options struct {
	Auth      guard.Guard
	Now       func() time.Time
	Unit      database.Unit
	Receipts  database.Receipts
	Store     Store
	Authorize func(context.Context, *database.Work, string, string, string) error
	Process   func(context.Context, *database.Work, string, string, string) error
}
type repository struct{ options Options }
type payload struct{ Account, Document string }

func (r repository) Submit(c context.Context, v types.Submission) (string, error) {
	o := r.options
	var result []byte
	publisher := outbox.Publisher{Store: o.Store, Receivers: map[event.Key][]string{{Type: Kind, Version: 1}: {"catalog"}}}
	err := o.Unit.Within(c, database.Options{Retry: true}, func(ctx context.Context, w *database.Work) error {
		if e := o.Authorize(ctx, w, v.Account, v.Tenant, v.Document); e != nil {
			return e
		}
		body, e := json.Marshal(payload{v.Account, v.Document})
		if e != nil {
			return e
		}
		result, e = database.Once(ctx, w, o.Receipts, database.Key{Account: v.Account, Tenant: v.Tenant, Operation: "exports.create", Intent: v.Intent}, body, func() ([]byte, error) {
			evt := event.Event{ID: v.Attempt, Type: Kind, Producer: "catalog", CorrelationID: v.Attempt, TenantID: v.Tenant, Version: 1, OccurredAt: o.Now(), Payload: body}
			return []byte(v.Attempt), publisher.Emit(ctx, w, evt, "")
		})
		return e
	})
	if err != nil {
		return "", err
	}
	return string(result), nil
}

// Module registers both the route and the consumer before the host freezes its registries.
func Module(o Options) fx.Option {
	if o.Auth == nil || o.Now == nil || o.Store == nil || o.Receipts == nil || o.Unit.Begin == nil || o.Authorize == nil || o.Process == nil {
		return fx.Error(errors.New("missing export dependency"))
	}
	return fx.Module("catalog.exports", fx.Provide(
		func() services.Repository { return repository{o} },
		func(r services.Repository) services.Service { return services.Service{Repo: r} },
		func(s services.Service) controllers.Controller { return controllers.Controller{Service: s} }, fx.Private),
		fx.Invoke(func(r *router.Registry, w *queue.Worker, c controllers.Controller) error {
			listener := event.Listener{Name: "catalog", Handle: func(ctx context.Context, work *database.Work, e event.Event) error {
				var p payload
				if json.Unmarshal(e.Payload, &p) != nil || p.Account == "" || p.Document == "" || e.TenantID == "" {
					return queue.Permanent
				}
				if err := o.Authorize(ctx, work, p.Account, e.TenantID, p.Document); err != nil {
					return err
				}
				return o.Process(ctx, work, p.Account, e.TenantID, p.Document)
			}}
			if err := w.RegisterJob("catalog/"+Kind, 1, outbox.Consumer(o.Store, listener)); err != nil {
				return err
			}
			return c.Register(r, o.Auth)
		}))
}
