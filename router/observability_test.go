package router_test

import (
	"bytes"
	"context"
	"errors"
	"github.com/espitman/GoStrix/common/pipe"
	logs "github.com/espitman/GoStrix/module/logger/slog"
	"github.com/espitman/GoStrix/module/metrics"
	"github.com/espitman/GoStrix/router"
	"github.com/espitman/GoStrix/router/chi"
	"go.uber.org/fx/fxevent"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestK07SafeOutcome(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(slog.NewJSONHandler(&buf, nil))
	logs.Fx(l).LogEvent(&fxevent.Started{Err: errors.New("postgres://contains-secret")})
	m := new(metrics.Metrics)
	r := router.New(chi.New(), router.Policies{})
	r.Logger = logs.Logger{Log: l}
	r.Observer = m
	if e := router.Register(r.Group("", router.Policies{}), spec(), pipe.JSON[input](nil), func(context.Context, input) (int, error) { return 0, errors.New("contains-secret") }); e != nil {
		t.Fatal(e)
	}
	h, e := r.Freeze()
	if e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"/create", "/contains-secret"} {
		w := httptest.NewRecorder()
		q := httptest.NewRequest("POST", path, strings.NewReader(`{"name":"contains-secret"}`))
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Authorization", "contains-secret")
		h.ServeHTTP(w, q)
		id := w.Header().Get("X-Request-ID")
		if id == "" || strings.Count(buf.String(), id) != 1 || strings.Contains(buf.String()+w.Body.String(), "contains-secret") {
			t.Fatal(buf.String(), w.Body.String())
		}
	}
	v := m.Snapshot()
	if len(v) != 2 || v[metrics.Key{Operation: "create", Status: 500}].Count != 1 || v[metrics.Key{Operation: "unmatched", Status: 404}].Count != 1 {
		t.Fatal(v)
	}
}
