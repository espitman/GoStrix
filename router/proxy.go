package router

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/common/exception"
	"net/http"
	"net/http/httputil"
	"net/url"
)

func RegisterProxy(g Group, s Spec, target url.URL) error {
	if target.Hostname() == "" || target.Fragment != "" || target.Opaque != "" || target.User != nil || target.Scheme != "http" && target.Scheme != "https" {
		return errors.New("invalid proxy destination")
	}
	p := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		for _, k := range []string{"X-User-ID", "X-Account-ID", "X-Tenant-ID", "X-Service-ID", "X-Permissions", "X-Session-ID"} {
			r.Out.Header.Del(k)
		}
		r.SetURL(&target)
		r.SetXForwarded()
	}, ErrorHandler: func(w http.ResponseWriter, q *http.Request, e error) {
		status := 502
		code := "GW_UPSTREAM_UNREACHABLE"
		var too *http.MaxBytesError
		if errors.Is(e, context.DeadlineExceeded) {
			status = 504
			code = "GW_UPSTREAM_TIMEOUT"
		}
		if errors.As(e, &too) {
			status = 413
			code = "BODY_TOO_LARGE"
		}
		fail(w, q.Context(), &exception.Error{Status: status, Code: code}, status, q.Header.Get("X-Request-ID"), merge(g.p, s.Policies).Filters)
	}}
	return g.add(route{Spec: s, pass: p})
}
func RegisterStream(g Group, s Spec, h http.Handler) error {
	if h == nil || s.Method != "GET" {
		return errors.New("invalid stream")
	}
	return g.add(route{Spec: s, pass: h, stream: true})
}
