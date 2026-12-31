package testkit

import (
	"context"
	"testing"
	"time"
)

func TestK06Determinism(t *testing.T) {
	var a, b Clock
	a.Advance(time.Second)
	b.Advance(time.Second)
	if !a.Now().Equal(b.Now()) || a.ID() != b.ID() || a.ID() != "2" {
		t.Fatal("unstable clock or identifiers")
	}
	var trace Trace
	c, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	go trace.Record(c, "start", "1", 200)
	if e := trace.Wait(c, 1); e != nil {
		t.Fatal(e)
	}
	x := trace.Entries()
	x[0].Operation = "changed"
	if trace.Entries()[0].Operation != "start" {
		t.Fatal("shared trace")
	}
	cancel()
	if trace.Wait(c, 2) != context.Canceled {
		t.Fatal("wait ignored cancellation")
	}
}
