package router_test

import (
	"context"
	reqctx "github.com/espitman/GoStrix/common/context"
	"github.com/espitman/GoStrix/common/guard"
	ws "github.com/espitman/GoStrix/module/websocket"
	"github.com/espitman/GoStrix/router"
	"github.com/espitman/GoStrix/router/chi"
	"github.com/gorilla/websocket"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestK20ProtectedStream(t *testing.T) {
	auth := guard.Func(func(c context.Context, s *reqctx.Scope) error {
		if router.Header(c, "Authorization") == "allowed" {
			return s.Identify(reqctx.Principal{Kind: "service", ServiceID: "sample"})
		}
		return nil
	})
	r := router.New(chi.New(), router.Policies{Guards: []guard.Guard{auth}})
	stream := &ws.Server{Handle: func(c context.Context, b []byte) ([]byte, error) {
		if string(b) == "panic" {
			panic("handler")
		}
		v, _ := reqctx.From(c)
		return []byte(v.Principal.ServiceID), nil
	}}
	if e := router.RegisterStream(r.Group("", router.Policies{}), router.Spec{Operation: "stream", Method: "GET", Path: "/events", Access: router.Authenticated}, stream); e != nil {
		t.Fatal(e)
	}
	h, e := r.Freeze()
	if e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	addr := "ws" + strings.TrimPrefix(srv.URL, "http") + "/events"
	_, res, e := websocket.DefaultDialer.Dial(addr, nil)
	if e == nil || res == nil || res.StatusCode != 401 {
		t.Fatal(e, res)
	}
	res.Body.Close()
	c, _, e := websocket.DefaultDialer.Dial(addr, http.Header{"Authorization": {"allowed"}})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if e = c.WriteMessage(1, []byte("ping")); e != nil {
		t.Fatal(e)
	}
	_, b, e := c.ReadMessage()
	if e != nil || string(b) != "sample" {
		t.Fatal(string(b), e)
	}
	if e = c.WriteMessage(1, []byte("panic")); e != nil {
		t.Fatal(e)
	}
	if _, b, e = c.ReadMessage(); e == nil || len(b) > 0 {
		t.Fatal("unexpected second response")
	}
}

func TestK20ProxyIdentityAndBytes(t *testing.T) {
	const original = " exact\r\nbytes\x00"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Account-ID") != "" || r.Header.Get("X-Tenant-ID") != "" || r.Header.Get("X-Request-ID") == "" {
			t.Error("invalid forwarded headers")
		}
		w.WriteHeader(207)
		io.Copy(w, r.Body)
	}))
	defer upstream.Close()
	u, e := url.Parse(upstream.URL)
	if e != nil {
		t.Fatal(e)
	}
	r := router.New(chi.New(), router.Policies{})
	if e = router.RegisterProxy(r.Group("", router.Policies{}), spec(), *u); e != nil {
		t.Fatal(e)
	}
	h, e := r.Freeze()
	if e != nil {
		t.Fatal(e)
	}
	q := httptest.NewRequest("POST", "/create", strings.NewReader(original))
	q.Header.Set("X-Account-ID", "untrusted")
	q.Header.Set("X-Tenant-ID", "untrusted")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	if w.Code != 207 || w.Body.String() != original {
		t.Fatal(w.Code, w.Body.String())
	}
	upstream.Close()
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/create", nil))
	if w.Code != 502 || !strings.Contains(w.Body.String(), "GW_UPSTREAM_UNREACHABLE") {
		t.Fatal(w.Code, w.Body.String())
	}
}
