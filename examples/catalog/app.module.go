package main

import (
	"github.com/espitman/GoStrix/examples/catalog/modules/documents"
	"github.com/espitman/GoStrix/module/config"
	"github.com/espitman/GoStrix/module/health"
	"github.com/espitman/GoStrix/module/lifecycle"
	logs "github.com/espitman/GoStrix/module/logger/slog"
	"github.com/espitman/GoStrix/module/metrics"
	"github.com/espitman/GoStrix/router"
	"github.com/espitman/GoStrix/router/chi"
	"go.uber.org/fx"
	"log/slog"
	"net/http"
	"os"
)

func AppModule() fx.Option {
	v := map[string]string{}
	if a, ok := os.LookupEnv("ADDR"); ok {
		v["ADDR"] = a
	}
	return fx.Options(config.Module(v), health.Module(), metrics.Module(), fx.Provide(func(m *metrics.Metrics) *router.Registry {
		r := router.New(chi.New(), router.Policies{})
		r.Observer = m
		r.Logger = logs.Logger{Log: slog.Default()}
		return r
	}), documents.Module(nil), fx.Invoke(func(drain *lifecycle.Group, l fx.Lifecycle, stop fx.Shutdowner, c config.Config, r *router.Registry, state *health.State) error {
		h, e := r.Freeze()
		if e != nil {
			return e
		}
		m := http.NewServeMux()
		state.Register(m)
		m.Handle("/", h)
		router.Serve(l, stop, c.Address(), m, state, drain)
		return nil
	}))
}
