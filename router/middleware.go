package router

import (
	"bufio"
	"context"
	"github.com/espitman/GoStrix/module/logger"
	"net"
	"net/http"
	"time"
)

type credentials struct{}

// Header is available to guards only. Request secrets do not enter the application context.
func Header(ctx context.Context, name string) string {
	h, _ := ctx.Value(credentials{}).(http.Header)
	return h.Get(name)
}

type tracked struct {
	http.ResponseWriter
	status int
}

func (w *tracked) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *tracked) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}
func (w *tracked) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(b)
}
func (w *tracked) Flush() {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	http.NewResponseController(w.ResponseWriter).Flush()
}
func (w *tracked) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	c, b, e := http.NewResponseController(w.ResponseWriter).Hijack()
	if e == nil {
		w.status = 101
	}
	return c, b, e
}
func observe(ctx context.Context, m Observer, l logger.Logger, op, id string, status int, t time.Time) {
	if m != nil {
		func() { defer func() { recover() }(); m.Observe(op, status, time.Since(t)) }()
	}
	if l != nil {
		func() { defer func() { recover() }(); l.Record(ctx, op, id, status) }()
	}
}
