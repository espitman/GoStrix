package websocket

import (
	"context"
	"github.com/gorilla/websocket"
	"net/http"
	"sync"
	"time"
)

type Server struct {
	Handle  func(context.Context, []byte) ([]byte, error)
	Limit   int64
	mu      sync.Mutex
	closed  bool
	pending int
	active  map[*websocket.Conn]context.CancelFunc
	wg      sync.WaitGroup
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.closed || len(s.active)+s.pending >= 256 || s.Handle == nil {
		s.mu.Unlock()
		w.WriteHeader(503)
		return
	}
	if s.active == nil {
		s.active = map[*websocket.Conn]context.CancelFunc{}
	}
	s.pending++
	s.wg.Add(1)
	s.mu.Unlock()
	defer s.wg.Done()
	u := websocket.Upgrader{HandshakeTimeout: 5 * time.Second}
	c, e := u.Upgrade(w, r, nil)
	s.mu.Lock()
	s.pending--
	if e != nil || s.closed {
		s.mu.Unlock()
		if c != nil {
			c.Close()
		}
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	s.active[c] = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		c.Close()
		s.mu.Lock()
		delete(s.active, c)
		s.mu.Unlock()
		recover()
	}()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	limit := s.Limit
	if limit <= 0 {
		limit = 65536
	}
	c.SetReadLimit(limit)
	for {
		c.SetReadDeadline(time.Now().Add(time.Minute))
		kind, b, e := c.ReadMessage()
		if e != nil {
			return
		}
		out, e := s.Handle(ctx, b)
		if e != nil || int64(len(out)) > limit {
			return
		}
		c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if c.WriteMessage(kind, out) != nil {
			return
		}
	}
}
func (s *Server) closeConnections() {
	s.mu.Lock()
	s.closed = true
	for c, cancel := range s.active {
		cancel()
		c.Close()
	}
	s.mu.Unlock()
}
func (s *Server) Stop(ctx context.Context) error {
	s.closeConnections()
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return nil
	}
}
