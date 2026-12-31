package chi

import (
	"github.com/espitman/GoStrix/router"
	"github.com/go-chi/chi/v5"
	"net/http"
)

type Adapter struct{ *chi.Mux }

func New() router.Adapter { return Adapter{chi.NewRouter()} }
func (a Adapter) Params(r *http.Request) map[string]string {
	p := chi.RouteContext(r.Context()).URLParams
	m := map[string]string{}
	for i, k := range p.Keys {
		m[k] = p.Values[i]
	}
	return m
}
