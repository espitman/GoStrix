package metrics

import (
	"maps"
	"sync"
	"time"
)

type Key struct {
	Operation string
	Status    int
}
type Value struct {
	Count    int64
	Duration time.Duration
}
type Metrics struct {
	mu     sync.Mutex
	values map[Key]Value
}

func (m *Metrics) Observe(op string, status int, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.values == nil {
		m.values = map[Key]Value{}
	}
	k := Key{op, status}
	v := m.values[k]
	v.Count++
	v.Duration += d
	m.values[k] = v
}
func (m *Metrics) Snapshot() map[Key]Value {
	m.mu.Lock()
	defer m.mu.Unlock()
	return maps.Clone(m.values)
}
