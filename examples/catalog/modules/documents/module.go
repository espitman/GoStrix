package documents

import (
	"github.com/espitman/GoStrix/common/guard"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/controllers"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/services"
	"github.com/espitman/GoStrix/router"
	"go.uber.org/fx"
)

// Module exposes sample documents publicly only when auth is nil.
func Module(auth guard.Guard) fx.Option {
	return fx.Module("catalog.documents", fx.Supply(services.Documents{}, fx.Private), fx.Provide(func(s services.Documents) controllers.Documents { return controllers.Documents{Service: s} }, fx.Private), fx.Invoke(func(r *router.Registry, c controllers.Documents) error { return c.Register(r, auth) }))
}
