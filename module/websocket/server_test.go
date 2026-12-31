package websocket

import (
	"context"
	"github.com/gorilla/websocket"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEchoAndStop(t *testing.T) {
	s := &Server{Handle: func(c context.Context, b []byte) ([]byte, error) { return b, nil }}
	srv := httptest.NewServer(s)
	defer srv.Close()
	c, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(time.Second))
	if e = c.WriteMessage(1, []byte("hello")); e != nil {
		t.Fatal(e)
	}
	_, b, e := c.ReadMessage()
	if e != nil || string(b) != "hello" {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if s.Stop(ctx) != nil {
		t.Fatal("stop")
	}
	if _, _, e = c.ReadMessage(); e == nil {
		t.Fatal("still open")
	}
}
