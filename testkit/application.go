package testkit

import (
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func Start(t *testing.T, opts ...fx.Option) *fxtest.App {
	t.Helper()
	a := fxtest.New(t, opts...).RequireStart()
	t.Cleanup(func() { a.RequireStop() })
	return a
}
func Request(h http.Handler, method, url, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
