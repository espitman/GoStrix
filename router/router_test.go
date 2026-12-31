package router_test

import (
	"context"
	"errors"
	reqctx "github.com/espitman/GoStrix/common/context"
	"github.com/espitman/GoStrix/common/dto/response"
	"github.com/espitman/GoStrix/common/exception"
	"github.com/espitman/GoStrix/common/filter"
	"github.com/espitman/GoStrix/common/guard"
	"github.com/espitman/GoStrix/common/interceptor"
	"github.com/espitman/GoStrix/common/pipe"
	"github.com/espitman/GoStrix/router"
	"github.com/espitman/GoStrix/router/chi"
	"github.com/espitman/GoStrix/testkit"
	"github.com/go-playground/validator/v10"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type input struct {
	Name  string         `json:"name" validate:"required"`
	Child map[string]int `json:"child"`
}

func spec() router.Spec {
	return router.Spec{Operation: "create", Method: "POST", Path: "/create", Access: router.Public, MaxBody: 64}
}
func TestPipeline(t *testing.T) {
	var order string
	calls := 0
	wrap := func(name string) router.Policies {
		return router.Policies{Interceptors: []interceptor.Interceptor{interceptor.Func(func(ctx context.Context, s *reqctx.Scope, n interceptor.Next) (interceptor.Result, error) {
			order += name
			defer func() { order += name }()
			return n(ctx)
		})}}
	}
	r := router.New(chi.New(), wrap("a"))
	g := r.Group("/v1", wrap("b"))
	s := spec()
	s.Policies = wrap("c")
	e := router.Register(g, s, pipe.JSON[input](validator.New()), func(c context.Context, x input) (string, error) {
		calls++
		order += "x"
		if x.Name == "panic" {
			panic("private")
		}
		return x.Name, nil
	})
	if e != nil {
		t.Fatal(e)
	}
	h, e := r.Freeze()
	if e != nil {
		t.Fatal(e)
	}
	for b, code := range map[string]int{`{"name":"ok"}`: 200, `{}`: 422, `null`: 400, `{"name":"x","extra":1}`: 400, `{"name":"x","child":{"x":1,"x":2}}`: 400, `{}{}`: 400, strings.Repeat(" ", 65): 413, `{"name":"panic"}`: 500} {
		order = ""
		w := testkit.Request(h, "POST", "/v1/create", b)
		if w.Code != code || strings.Contains(w.Body.String(), "private") || code == 200 && order != "abcxcba" {
			t.Fatal(b, w.Code, order, w.Body.String())
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	if w := testkit.Request(h, "GET", "/v1/create", ""); w.Code != 405 || w.Header().Get("Allow") == "" {
		t.Fatal(w.Code, w.Header())
	}
}

type unread struct{}

func (unread) Read([]byte) (int, error) { panic("read before guard") }
func TestGuard(t *testing.T) {
	r := router.New(chi.New(), router.Policies{Guards: []guard.Guard{guard.Func(func(context.Context, *reqctx.Scope) error { return exception.HTTP(403) })}})
	g := r.Group("", router.Policies{})
	register := func() error {
		return router.Register(g, spec(), pipe.JSON[input](nil), func(context.Context, input) (int, error) { panic("called") })
	}
	if register() != nil || register() == nil {
		t.Fatal("duplicate")
	}
	h, _ := r.Freeze()
	if register() == nil {
		t.Fatal("late")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/create", unread{}))
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
func TestProxy(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(207); io.Copy(w, r.Body) }))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	r := router.New(chi.New(), router.Policies{})
	if e := router.RegisterProxy(r.Group("", router.Policies{}), spec(), *u); e != nil {
		t.Fatal(e)
	}
	h, _ := r.Freeze()
	b := "  raw\x00"
	w := testkit.Request(h, "POST", "/create", b)
	if w.Code != 207 || w.Body.String() != b {
		t.Fatal(w.Code)
	}
}
func TestOnce(t *testing.T) {
	calls := 0
	r := router.New(chi.New(), router.Policies{Interceptors: []interceptor.Interceptor{interceptor.Func(func(c context.Context, s *reqctx.Scope, n interceptor.Next) (interceptor.Result, error) {
		n(c)
		return n(c)
	})}})
	e := router.Register(r.Group("", router.Policies{}), spec(), pipe.JSON[input](nil), func(context.Context, input) (int, error) { calls++; return 0, errors.New("secret") })
	if e != nil {
		t.Fatal(e)
	}
	h, _ := r.Freeze()
	w := testkit.Request(h, "POST", "/create", "{}")
	if calls != 1 || w.Code != 500 || strings.Contains(w.Body.String(), "secret") {
		t.Fatal(w.Code, calls)
	}
}

type testFilter string

func (testFilter) Match(error) bool { return true }
func (f testFilter) Map(context.Context, error) filter.Failure {
	return filter.Failure{Status: 409, Error: response.Error{Code: string(f)}}
}
func TestFilterOrder(t *testing.T) {
	p := func(s string) router.Policies {
		return router.Policies{Filters: []filter.ExceptionFilter{testFilter(s)}}
	}
	r := router.New(chi.New(), p("global"))
	s := spec()
	s.Policies = p("local")
	if e := router.Register(r.Group("", p("module")), s, pipe.JSON[input](nil), func(context.Context, input) (int, error) { return 0, errors.New("private") }); e != nil {
		t.Fatal(e)
	}
	r.OpenAPI = map[string]string{"POST /create": "other"}
	if _, e := r.Freeze(); e == nil {
		t.Fatal("contract mismatch")
	}
	r.OpenAPI["POST /create"] = "create"
	h, e := r.Freeze()
	if e != nil {
		t.Fatal(e)
	}
	w := testkit.Request(h, "POST", "/create", "{}")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "local") || strings.Contains(w.Body.String(), "private") {
		t.Fatal(w.Body.String())
	}
}
func TestRouteContracts(t *testing.T) {
	r := router.New(chi.New(), router.Policies{})
	add := func(path string, access router.Access) error {
		s := spec()
		s.Access = access
		s.Path = path
		s.Operation = path
		return router.Register(r.Group("", router.Policies{}), s, pipe.JSON[input](nil), func(context.Context, input) (int, error) { return 1, nil })
	}
	if add("/no-policy", 0) == nil || add("/users/{id}", router.Public) != nil || add("/users/{name}", router.Public) == nil || add("/users/new", router.Public) != nil {
		t.Fatal("unexpected path resolution")
	}
}
