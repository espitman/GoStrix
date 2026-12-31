package config

import (
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	for _, v := range []map[string]string{{"SECRET": "private"}, {"ADDR": "private:99999"}} {
		if _, e := Load(v); e == nil || strings.Contains(e.Error(), "private") {
			t.Fatal(e)
		}
	}
	v := map[string]string{"ADDR": "127.0.0.1:9090"}
	c, e := Load(v)
	v["ADDR"] = "changed"
	if e != nil || c.Address() != "127.0.0.1:9090" {
		t.Fatal(c, e)
	}
}

func TestAtomicConfig(t *testing.T) {
	l, e := NewLive(nil)
	if e != nil {
		t.Fatal(e)
	}
	if l.Replace(1, map[string]string{"ADDR": "bad"}) == nil || l.Snapshot().Version != 1 {
		t.Fatal("invalid swap")
	}
	if l.Replace(1, map[string]string{"ADDR": "localhost:9999"}) != nil || l.Replace(1, nil) == nil || l.Snapshot().Version != 2 {
		t.Fatal("stale config")
	}
}
func TestK03InvalidDestinations(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:+80", "localhost:0", "127.0.0.1:65536", "http://user:private@localhost:80", ":8080"} {
		if _, e := Load(map[string]string{"ADDR": addr}); e == nil || strings.Contains(e.Error(), "private") {
			t.Fatal(e)
		}
	}
}
