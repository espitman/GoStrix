package health

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/testkit"
	"net/http"
	"testing"
)

func TestReadiness(t *testing.T) {
	s := &State{Checks: []Checker{{Name: "aux", Check: func(context.Context) error { return errors.New("unavailable") }}}}
	m := http.NewServeMux()
	s.Register(m)
	check := func(code int) {
		if testkit.Request(m, "GET", "/readyz", "").Code != code || testkit.Request(m, "GET", "/livez", "").Code != 200 {
			t.Fatal(code)
		}
	}
	check(503)
	s.Ready(true)
	check(200)
	s.Checks[0].Required = true
	check(503)
}
