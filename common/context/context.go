package context

import (
	"context"
	"errors"
	"slices"
	"time"
)

type Principal struct {
	Kind, AccountID, SessionID, ServiceID, TenantID string
	Permissions                                     []string
}
type RequestContext struct {
	ID, TraceID, Operation, Route, Version string
	Started, Deadline                      time.Time
	Transport                              string
	Principal                              Principal
}
type Scope struct {
	info   RequestContext
	sealed bool
}

func New(info RequestContext) *Scope {
	info.Principal.Permissions = slices.Clone(info.Principal.Permissions)
	return &Scope{info: info}
}
func (s *Scope) Identify(p Principal) error {
	if s.sealed || s.info.Principal.Kind != "" || !slices.Contains([]string{"anonymous", "user", "service", "operator"}, p.Kind) {
		return errors.New("invalid identity assignment")
	}
	p.Permissions = slices.Clone(p.Permissions)
	s.info.Principal = p
	return nil
}
func (s *Scope) View() RequestContext {
	v := s.info
	v.Principal.Permissions = slices.Clone(v.Principal.Permissions)
	return v
}

type key struct{}

func (s *Scope) Seal(ctx context.Context) context.Context {
	s.sealed = true
	return context.WithValue(ctx, key{}, s)
}
func From(ctx context.Context) (RequestContext, bool) {
	s, ok := ctx.Value(key{}).(*Scope)
	if !ok {
		return RequestContext{}, false
	}
	return s.View(), true
}

func (s *Scope) Owns(ctx context.Context) bool { return s.sealed && ctx.Value(key{}) == s }
