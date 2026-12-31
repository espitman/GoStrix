package router

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/common/filter"
	"github.com/espitman/GoStrix/common/guard"
	"github.com/espitman/GoStrix/common/interceptor"
	"github.com/espitman/GoStrix/common/pipe"
	"github.com/espitman/GoStrix/module/logger"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Adapter interface {
	http.Handler
	Method(string, string, http.Handler)
	Params(*http.Request) map[string]string
	NotFound(http.HandlerFunc)
	MethodNotAllowed(http.HandlerFunc)
}
type Policies struct {
	Guards       []guard.Guard
	Interceptors []interceptor.Interceptor
	Filters      []filter.ExceptionFilter
	IDs          []string
}

func merge(a, b Policies) Policies {
	return Policies{slices.Concat(a.Guards, b.Guards), slices.Concat(a.Interceptors, b.Interceptors), slices.Concat(b.Filters, a.Filters), slices.Concat(a.IDs, b.IDs)}
}

type Access int

const (
	Public Access = iota + 1
	Authenticated
)

type Spec struct {
	Operation, Method, Path, Version string
	Access                           Access
	Permissions                      []string
	Status                           int
	Timeout                          time.Duration
	MaxBody                          int64
	Policies                         Policies
	NeedsQueue                       bool
}
type Observer interface {
	Observe(string, int, time.Duration)
}
type Registry struct {
	Logger     logger.Logger
	adapter    Adapter
	global     Policies
	routes     []route
	frozen     bool
	OpenAPI    map[string]string
	Observer   Observer
	QueueReady func() bool
}
type Group struct {
	r      *Registry
	prefix string
	p      Policies
}
type route struct {
	stream bool
	Spec
	run  func(context.Context, pipe.Input) (any, error)
	pass http.Handler
}

func New(a Adapter, p Policies) *Registry { return &Registry{adapter: a, global: merge(Policies{}, p)} }
func (r *Registry) Group(prefix string, p Policies) Group {
	return Group{r, prefix, merge(r.global, p)}
}
func (g Group) Group(prefix string, p Policies) Group {
	return Group{g.r, g.prefix + prefix, merge(g.p, p)}
}

type Controller[I, O any] func(context.Context, I) (O, error)

func Register[I, O any](g Group, s Spec, p pipe.Pipe[I], c Controller[I, O], checks ...pipe.Validate[I]) error {
	if p == nil || c == nil {
		return errors.New("missing pipe or controller")
	}
	for _, check := range checks {
		if check == nil {
			return errors.New("nil validator")
		}
	}
	checks = slices.Clone(checks)
	return g.add(route{Spec: s, run: func(ctx context.Context, in pipe.Input) (any, error) {
		x, e := p(ctx, in)
		if e != nil {
			return nil, e
		}
		for _, check := range checks {
			if e = check(ctx, x); e != nil {
				return nil, e
			}
		}
		return c(ctx, x)
	}})
}

var segment = regexp.MustCompile("^[a-zA-Z0-9._~-]+$|^\\{[a-zA-Z_][a-zA-Z_0-9]*\\}$")

func overlap(a, b string) bool {
	aa, bb := strings.Split(a, "/"), strings.Split(b, "/")
	if len(aa) != len(bb) {
		return false
	}
	left, right := false, false
	for i, x := range aa {
		y := bb[i]
		if x == y {
			continue
		}
		u, v := strings.HasPrefix(x, "{"), strings.HasPrefix(y, "{")
		if !u && !v {
			return false
		}
		left = left || u && !v
		right = right || v && !u
	}
	return left == right
}
func (g Group) add(t route) error {
	r := g.r
	t.Path = g.prefix + t.Path
	t.Policies = merge(g.p, t.Policies)
	t.Permissions = slices.Clone(t.Permissions)
	if r.frozen || t.Operation == "" || !strings.HasPrefix(t.Path, "/") || !slices.Contains([]string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}, t.Method) || t.Access != Public && t.Access != Authenticated || t.Access == Public && len(t.Permissions) > 0 || t.MaxBody < 0 || t.Timeout < 0 {
		return errors.New("invalid route or frozen registry")
	}
	if t.Version != "" && (!strings.HasPrefix(g.prefix+"/", "/"+t.Version+"/") || !segment.MatchString(t.Version) || strings.Contains(t.Version, "{")) {
		return errors.New("route version must match group prefix")
	}
	for _, v := range t.Policies.Guards {
		if v == nil {
			return errors.New("nil guard")
		}
	}
	for _, v := range t.Policies.Interceptors {
		if v == nil {
			return errors.New("nil interceptor")
		}
	}
	for _, v := range t.Policies.Filters {
		if v == nil {
			return errors.New("nil filter")
		}
	}
	if t.Path != "/" {
		params := map[string]bool{}
		for _, x := range strings.Split(t.Path[1:], "/") {
			if strings.HasPrefix(x, "{") {
				if params[x] {
					return errors.New("duplicate path parameter")
				}
				params[x] = true
			}
			if !segment.MatchString(x) || x == "." || x == ".." {
				return errors.New("invalid path")
			}
		}
	}
	for _, old := range r.routes {
		if old.Operation == t.Operation || old.Method == t.Method && overlap(old.Path, t.Path) {
			return errors.New("duplicate or ambiguous route")
		}
	}
	seen := map[string]bool{}
	for _, id := range t.Policies.IDs {
		if id == "" || seen[id] {
			return errors.New("duplicate policy")
		}
		seen[id] = true
	}
	if t.Status == 0 {
		t.Status = 200
	}
	if t.Status < 200 || t.Status > 299 {
		return errors.New("invalid success status")
	}
	if t.Timeout == 0 {
		t.Timeout = 15 * time.Second
	}
	r.routes = append(r.routes, t)
	return nil
}
func (r *Registry) Freeze() (http.Handler, error) {
	if r.frozen {
		return nil, errors.New("already frozen")
	}
	if r.OpenAPI != nil {
		if len(r.OpenAPI) != len(r.routes) {
			return nil, errors.New("OpenAPI count mismatch")
		}
		for _, t := range r.routes {
			if r.OpenAPI[t.Method+" "+t.Path] != t.Operation {
				return nil, errors.New("OpenAPI mismatch")
			}
		}
	}
	r.frozen = true
	for _, t := range r.routes {
		r.adapter.Method(t.Method, t.Path, http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { r.serve(t, w, q) }))
	}
	r.adapter.NotFound(r.reject(404))
	r.adapter.MethodNotAllowed(r.reject(405))
	return r.adapter, nil
}
