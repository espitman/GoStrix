package main

import (
	"context"
	reqctx "github.com/espitman/GoStrix/common/context"
	"github.com/espitman/GoStrix/common/guard"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/controllers"
	"github.com/espitman/GoStrix/router"
	"github.com/espitman/GoStrix/router/chi"
	"github.com/espitman/GoStrix/testkit"
	"testing"
)

func TestDocuments(t *testing.T) {
	for _, tc := range []struct {
		kind        string
		permissions []string
		status      int
	}{{"", nil, 401}, {"user", nil, 403}, {"user", []string{"documents.read"}, 200}} {
		r := router.New(chi.New(), router.Policies{})
		auth := guard.Func(func(ctx context.Context, s *reqctx.Scope) error {
			if tc.kind == "" {
				return nil
			}
			return s.Identify(reqctx.Principal{Kind: tc.kind, Permissions: tc.permissions})
		})
		if e := (controllers.Documents{}).Register(r, auth); e != nil {
			t.Fatal(e)
		}
		h, e := r.Freeze()
		if e != nil {
			t.Fatal(e)
		}
		w := testkit.Request(h, "GET", "/v1/documents?limit=1", "")
		if w.Code != tc.status || w.Code == 200 && w.Body.String() != `["Design"]` {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
