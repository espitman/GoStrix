package router

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	reqctx "github.com/espitman/GoStrix/common/context"
	"github.com/espitman/GoStrix/common/dto/response"
	"github.com/espitman/GoStrix/common/exception"
	"github.com/espitman/GoStrix/common/filter"
	"github.com/espitman/GoStrix/common/interceptor"
	"github.com/espitman/GoStrix/common/pipe"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"time"
)

func id() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func (r *Registry) reject(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		start := time.Now()
		if status == 405 {
			var methods []string
			for _, t := range r.routes {
				if matches(t.Path, q.URL.Path) {
					methods = append(methods, t.Method)
				}
			}
			slices.Sort(methods)
			w.Header().Set("Allow", strings.Join(slices.Compact(methods), ", "))
		}
		i := id()
		w.Header().Set("X-Request-ID", i)
		actual := fail(w, q.Context(), exception.HTTP(status), status, i, r.global.Filters)
		observe(q.Context(), r.Observer, r.Logger, "unmatched", i, actual, start)
	}
}
func fail(w http.ResponseWriter, ctx context.Context, e error, status int, i string, fs []filter.ExceptionFilter) int {
	f := filter.Failure{Status: status, Error: response.Error{Code: strings.ReplaceAll(strings.ToUpper(http.StatusText(status)), " ", "_")}}
	func() {
		defer func() {
			if recover() != nil {
				f.Status = 500
			}
		}()
		var x *exception.Error
		if errors.As(e, &x) {
			f.Status = x.Status
			f.Error.Code = x.Code
			f.Error.Fields = x.Fields
		}
		if f.Status == 401 || f.Status == 403 || e == nil {
			return
		}
		for _, m := range fs {
			if m.Match(e) {
				f = m.Map(ctx, e)
				break
			}
		}
	}()
	if f.Status < 400 || f.Status > 599 || f.Status == 500 || f.Error.Code == "" {
		f.Status = 500
		f.Error = response.Error{Code: "INTERNAL_ERROR"}
	}
	f.Error.RequestID = i
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(f.Status)
	json.NewEncoder(w).Encode(map[string]any{"error": f.Error})
	return f.Status
}
func (r *Registry) serve(t route, w http.ResponseWriter, q *http.Request) {
	start := time.Now()
	i := id()
	ctx, cancel := context.WithTimeout(q.Context(), t.Timeout)
	defer cancel()
	status := 500
	sent := false
	defer func() {
		if v := recover(); v != nil {
			if !sent {
				status = fail(w, ctx, nil, 500, i, nil)
			} else {
				panic(http.ErrAbortHandler)
			}
		}
		observe(ctx, r.Observer, r.Logger, t.Operation, i, status, start)
	}()
	w.Header().Set("X-Request-ID", i)
	q.Header.Set("X-Request-ID", i)
	deadline, _ := ctx.Deadline()
	transport := "http"
	if t.stream {
		transport = "websocket"
	} else if t.pass != nil {
		transport = "proxy"
	}
	scope := reqctx.New(reqctx.RequestContext{Deadline: deadline, Transport: transport, ID: i, TraceID: i, Operation: t.Operation, Route: t.Path, Version: t.Version, Started: start})
	reject := func(err error) { sent = true; status = fail(w, ctx, err, 500, i, t.Policies.Filters) }
	guardCtx := context.WithValue(ctx, credentials{}, q.Header.Clone())
	for _, g := range t.Policies.Guards {
		if e := g.Check(guardCtx, scope); e != nil {
			reject(e)
			return
		}
	}
	p := scope.View().Principal
	if t.Access == Authenticated && (p.Kind == "" || p.Kind == "anonymous") {
		reject(exception.HTTP(401))
		return
	}
	for _, perm := range t.Permissions {
		if !slices.Contains(p.Permissions, perm) {
			reject(exception.HTTP(403))
			return
		}
	}
	if t.NeedsQueue && (r.QueueReady == nil || !r.QueueReady()) {
		reject(exception.HTTP(503))
		return
	}
	ctx = scope.Seal(ctx)
	next := interceptor.Next(func(c context.Context) (interceptor.Result, error) {
		if e := c.Err(); e != nil {
			return interceptor.Result{}, e
		}
		if t.pass != nil {
			if !t.stream && t.MaxBody > 0 {
				if q.ContentLength > t.MaxBody {
					return interceptor.Result{}, exception.HTTP(413)
				}
				q.Body = http.MaxBytesReader(w, q.Body, t.MaxBody)
			}
			sent = true
			status = 200
			tw := &tracked{ResponseWriter: w}
			if t.stream {
				c = scope.Seal(q.Context())
			}
			t.pass.ServeHTTP(tw, q.WithContext(c))
			if tw.status != 0 {
				status = tw.status
			}
			return interceptor.Result{}, nil
		}
		query, e := url.ParseQuery(q.URL.RawQuery)
		if e != nil {
			return interceptor.Result{}, exception.HTTP(400)
		}
		if q.ContentLength > t.MaxBody {
			return interceptor.Result{}, exception.HTTP(413)
		}
		b := http.MaxBytesReader(w, q.Body, t.MaxBody)
		if t.MaxBody == 0 {
			if _, e = io.ReadAll(b); e != nil {
				return interceptor.Result{}, exception.HTTP(413)
			}
		}
		x, e := t.run(c, pipe.Input{Params: r.adapter.Params(q), Query: query, Header: q.Header.Clone(), Body: b})
		return interceptor.Result{Status: t.Status, Body: x}, e
	})
	for _, a := range slices.Backward(t.Policies.Interceptors) {
		next = wrap(scope, a, next)
	}
	res, e := next(ctx)
	if sent {
		return
	}
	if e != nil {
		reject(e)
		return
	}
	if res.Status < 200 || res.Status > 299 {
		reject(nil)
		return
	}
	var b []byte
	if res.Status != 204 {
		b, e = json.Marshal(res.Body)
		if e != nil {
			reject(nil)
			return
		}
		w.Header().Set("Content-Type", "application/json")
	}
	for k, v := range res.Headers {
		w.Header()[k] = v
	}
	status = res.Status
	sent = true
	w.WriteHeader(status)
	if len(b) > 0 {
		w.Write(b)
	}
}

func matches(pattern, path string) bool {
	a, b := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(a) != len(b) {
		return false
	}
	for i, x := range a {
		if x != b[i] && (!strings.HasPrefix(x, "{") || b[i] == "") {
			return false
		}
	}
	return true
}
