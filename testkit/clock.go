package testkit

import (
	"fmt"
	"sync"
	"time"
)

type Clock struct {
	mu sync.Mutex
	t  time.Time
	id int
}

func (c *Clock) Now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *Clock) Advance(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.t = c.t.Add(d) }
func (c *Clock) ID() string              { c.mu.Lock(); defer c.mu.Unlock(); c.id++; return fmt.Sprint(c.id) }
