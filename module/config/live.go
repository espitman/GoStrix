package config

import (
	"errors"
	"sync/atomic"
)

// Live publishes complete validated snapshots. Consumers keep one snapshot per operation.
type Live struct{ current atomic.Pointer[Snapshot] }
type Snapshot struct {
	Version uint64
	Config  Config
}

func NewLive(values map[string]string) (*Live, error) {
	c, e := Load(values)
	if e != nil {
		return nil, e
	}
	l := new(Live)
	l.current.Store(&Snapshot{1, c})
	return l, nil
}
func (l *Live) Snapshot() Snapshot { return *l.current.Load() }
func (l *Live) Replace(expected uint64, values map[string]string) error {
	old := l.current.Load()
	if old.Version != expected {
		return errors.New("stale configuration")
	}
	c, e := Load(values)
	if e != nil {
		return e
	}
	if !l.current.CompareAndSwap(old, &Snapshot{old.Version + 1, c}) {
		return errors.New("configuration changed")
	}
	return nil
}
