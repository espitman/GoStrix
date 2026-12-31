package health

import (
	"context"
	"net/http"
	"sync/atomic"
)

type Checker struct {
	Name     string
	Required bool
	Check    func(context.Context) error
}
type State struct {
	ready  atomic.Bool
	Checks []Checker
}

func (s *State) Ready(v bool) { s.ready.Store(v) }
func (s *State) Status(ctx context.Context) (bool, map[string]bool) {
	ok := s.ready.Load()
	m := map[string]bool{}
	for _, c := range s.Checks {
		m[c.Name] = c.Check(ctx) == nil
		if c.Required && !m[c.Name] {
			ok = false
		}
	}
	return ok, m
}
func (s *State) Register(m *http.ServeMux) {
	m.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	m.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if ok, _ := s.Status(r.Context()); !ok {
			w.WriteHeader(503)
		}
	})
}
