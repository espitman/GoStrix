package metrics

import (
	"sync"
	"testing"
	"time"
)

func TestParallel(t *testing.T) {
	var m Metrics
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() { defer wg.Done(); m.Observe("read", 200, time.Second) }()
	}
	wg.Wait()
	k := Key{"read", 200}
	v := m.Snapshot()[k]
	if v.Count != 100 || v.Duration != 100*time.Second {
		t.Fatal(v)
	}
}
