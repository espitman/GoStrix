package router_test

import (
	"context"
	"errors"
	reqctx "github.com/espitman/GoStrix/common/context"
	"github.com/espitman/GoStrix/common/exception"
	"github.com/espitman/GoStrix/common/filter"
	"github.com/espitman/GoStrix/common/guard"
	"github.com/espitman/GoStrix/common/interceptor"
	"github.com/espitman/GoStrix/common/pipe"
	"github.com/espitman/GoStrix/router"
	"github.com/espitman/GoStrix/router/chi"
	"github.com/espitman/GoStrix/testkit"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestK09OperationSet(t *testing.T) {
	for _, bad := range []string{`{"openapi":"3.0.1","paths":{"/x":{"get":{}}}}`, `{"openapi":"3.1.0","paths":{"/x":{"get":{"operationId":"a"},"post":{"operationId":"a"}}}}`} {
		if _, e := router.ReadOperations(strings.NewReader(bad)); e == nil {
			t.Fatal("invalid schema")
		}
	}
	doc, e := router.ReadOperations(strings.NewReader(`{"openapi":"3.1.0","paths":{"/v1/create":{"post":{"operationId":"create"}}}}`))
	if e != nil {
		t.Fatal(e)
	}
	r := router.New(chi.New(), router.Policies{})
	g := r.Group("/v1", router.Policies{})
	register := func(v, path string) error {
		s := spec()
		s.Version = v
		s.Path = path
		return router.Register(g, s, pipe.JSON[input](nil), func(context.Context, input) (int, error) { return 1, nil })
	}
	if register("v2", "/create") == nil || register("v1", "/{a}/{a}") == nil || register("v1", "/create") != nil {
		t.Fatal("version or variables")
	}
	for _, m := range []map[string]string{{}, {"POST /v1/create": "create", "GET /x": "extra"}, {"POST /v1/create": "other"}} {
		r.OpenAPI = m
		if _, e := r.Freeze(); e == nil {
			t.Fatal(m)
		}
	}
	r.OpenAPI = doc
	if _, e = r.Freeze(); e != nil {
		t.Fatal(e)
	}
}
func TestK10CancellationAndScope(t *testing.T) {
	for _, detach := range []bool{false, true} {
		childStarted := make(chan struct{})
		cancelled := make(chan struct{})
		policy := interceptor.Func(func(c context.Context, s *reqctx.Scope, n interceptor.Next) (interceptor.Result, error) {
			if detach {
				return n(context.Background())
			}
			return n(c)
		})
		r := router.New(chi.New(), router.Policies{Interceptors: []interceptor.Interceptor{policy}})
		if e := router.Register(r.Group("", router.Policies{}), spec(), pipe.JSON[input](nil), func(c context.Context, v input) (string, error) {
			info, ok := reqctx.From(c)
			if !ok || info.ID == "" || info.Transport != "http" || info.Deadline.IsZero() {
				return "", errors.New("missing metadata")
			}
			close(childStarted)
			<-c.Done()
			close(cancelled)
			return "", c.Err()
		}); e != nil {
			t.Fatal(e)
		}
		h, e := r.Freeze()
		if e != nil {
			t.Fatal(e)
		}
		c, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		q := httptest.NewRequestWithContext(c, "POST", "/create", strings.NewReader("{}"))
		q.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		done := make(chan struct{})
		go func() { defer close(done); h.ServeHTTP(w, q) }()
		if !detach {
			select {
			case <-childStarted:
				cancel()
			case <-c.Done():
				t.Fatal(c.Err())
			}
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("handler stuck")
		}
		if detach && isClosed(childStarted) || !detach && !isClosed(cancelled) {
			t.Fatal("incorrect cancellation boundary")
		}
	}
}
func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}
func TestK11AllPermissionsBeforeBody(t *testing.T) {
	reads := 0
	perms := []string{"read"}
	a := guard.Func(func(c context.Context, s *reqctx.Scope) error {
		if router.Header(c, "Authorization") != "token" {
			return exception.HTTP(401)
		}
		return s.Identify(reqctx.Principal{Kind: "user", Permissions: perms})
	})
	r := router.New(chi.New(), router.Policies{Guards: []guard.Guard{a}})
	s := spec()
	s.Access = router.Authenticated
	s.Permissions = []string{"read", "edit"}
	if e := router.Register(r.Group("", router.Policies{}), s, func(context.Context, pipe.Input) (int, error) { reads++; return 1, nil }, func(context.Context, int) (int, error) { return 1, nil }); e != nil {
		t.Fatal(e)
	}
	h, e := r.Freeze()
	if e != nil {
		t.Fatal(e)
	}
	for _, want := range []int{401, 403, 200} {
		w := httptest.NewRecorder()
		q := httptest.NewRequest("POST", "/create", unread{})
		if want != 401 {
			q.Header.Set("Authorization", "token")
		}
		if want == 200 {
			perms = append(perms, "edit")
		}
		h.ServeHTTP(w, q)
		if w.Code != want || want != 200 && reads != 0 {
			t.Fatal(w.Code, reads)
		}
	}
}
func TestK12FailureUnwind(t *testing.T) {
	trace := ""
	var late interceptor.Next
	wrap := func(name string) router.Policies {
		return router.Policies{Interceptors: []interceptor.Interceptor{interceptor.Func(func(c context.Context, s *reqctx.Scope, n interceptor.Next) (interceptor.Result, error) {
			trace += name
			defer func() { trace += name }()
			late = n
			_, _ = n(c)
			return interceptor.Result{Status: 200}, nil
		})}}
	}
	r := router.New(chi.New(), wrap("a"))
	s := spec()
	s.Policies = wrap("c")
	if e := router.Register(r.Group("", wrap("b")), s, pipe.JSON[input](nil), func(context.Context, input) (int, error) { trace += "x"; return 0, exception.HTTP(409) }); e != nil {
		t.Fatal(e)
	}
	h, e := r.Freeze()
	if e != nil {
		t.Fatal(e)
	}
	w := testkit.Request(h, "POST", "/create", "{}")
	if w.Code != 409 || trace != "abcxcba" {
		t.Fatal(w.Code, trace)
	}
	if _, e = late(t.Context()); e == nil || trace != "abcxcba" {
		t.Fatal("late continuation accepted")
	}
}
func TestK13PresenceAndOutput(t *testing.T) {
	type dto struct {
		Name pipe.Optional[string] `json:"name"`
	}
	r := router.New(chi.New(), router.Policies{})
	if e := router.Register(r.Group("", router.Policies{}), spec(), pipe.JSON[dto](nil), func(_ context.Context, d dto) (string, error) {
		if !d.Name.Present {
			return "missing", nil
		}
		if d.Name.Null {
			return "null", nil
		}
		return "present", nil
	}); e != nil {
		t.Fatal(e)
	}
	h, e := r.Freeze()
	if e != nil {
		t.Fatal(e)
	}
	for b, v := range map[string]string{"{}": "missing", `{"name":null}`: "null", `{"name":""}`: "present"} {
		w := testkit.Request(h, "POST", "/create", b)
		if w.Code != 200 || w.Body.String() != "\""+v+"\"" {
			t.Fatal(w.Body.String())
		}
	}
}

type panicFilter struct{}

func (panicFilter) Match(error) bool                          { panic("secret") }
func (panicFilter) Map(context.Context, error) filter.Failure { panic("unexpected") }

type writer struct {
	*httptest.ResponseRecorder
	writes int
}

func (w *writer) WriteHeader(code int) { w.writes++; w.ResponseRecorder.WriteHeader(code) }
func TestK14SingleFallback(t *testing.T) {
	r := router.New(chi.New(), router.Policies{Filters: []filter.ExceptionFilter{panicFilter{}}})
	if e := router.Register(r.Group("", router.Policies{}), spec(), pipe.JSON[input](nil), func(context.Context, input) (int, error) { return 0, errors.New("secret") }); e != nil {
		t.Fatal(e)
	}
	h, e := r.Freeze()
	if e != nil {
		t.Fatal(e)
	}
	w := &writer{ResponseRecorder: httptest.NewRecorder()}
	q := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader("{}"))
	q.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(w, q)
	if w.writes != 1 || w.Code != 500 || strings.Contains(w.Body.String(), "secret") {
		t.Fatal(w.writes, w.Body.String())
	}
}
