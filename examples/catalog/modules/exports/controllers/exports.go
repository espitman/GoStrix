package controllers

import (
	"context"
	"errors"
	reqctx "github.com/espitman/GoStrix/common/context"
	"github.com/espitman/GoStrix/common/exception"
	"github.com/espitman/GoStrix/common/guard"
	"github.com/espitman/GoStrix/common/pipe"
	"github.com/espitman/GoStrix/examples/catalog/modules/exports/dto/request"
	"github.com/espitman/GoStrix/examples/catalog/modules/exports/dto/response"
	"github.com/espitman/GoStrix/examples/catalog/modules/exports/mappers"
	"github.com/espitman/GoStrix/examples/catalog/modules/exports/services"
	"github.com/espitman/GoStrix/module/database"
	"github.com/espitman/GoStrix/router"
	"github.com/go-playground/validator/v10"
	"strings"
)

type Controller struct{ Service services.Service }
type input struct {
	body request.Create
	key  string
}

func (c Controller) Register(r *router.Registry, auth guard.Guard) error {
	parse := pipe.JSON[request.Create](validator.New())
	s := router.Spec{Operation: "exports.create", Version: "v1", Path: "/exports", Method: "POST", Access: router.Authenticated, Status: 202, MaxBody: 4096, NeedsQueue: true, Permissions: []string{"exports.create"}, Policies: router.Policies{Guards: []guard.Guard{auth}}}
	return router.Register(r.Group("/v1", router.Policies{}), s, func(ctx context.Context, i pipe.Input) (input, error) {
		keys := i.Header.Values("Idempotency-Key")
		if len(keys) != 1 || len(keys[0]) > 128 || strings.TrimSpace(keys[0]) == "" {
			return input{}, exception.HTTP(400)
		}
		b, e := parse(ctx, i)
		return input{b, keys[0]}, e
	}, c.create)
}
func (c Controller) create(ctx context.Context, in input) (response.Accepted, error) {
	v, ok := reqctx.From(ctx)
	if !ok || v.Principal.AccountID == "" || v.Principal.TenantID == "" {
		return response.Accepted{}, exception.HTTP(403)
	}
	id, e := c.Service.Create(ctx, mappers.Submission(in.body, v.Principal.AccountID, v.Principal.TenantID, in.key, v.ID))
	switch {
	case errors.Is(e, database.ErrConflict):
		e = &exception.Error{Status: 409, Code: "IDEMPOTENCY_CONFLICT"}
	case errors.Is(e, database.ErrUnavailable):
		e = exception.HTTP(503)
	case errors.Is(e, services.ErrInvalid):
		e = exception.HTTP(400)
	}
	return response.Accepted{ID: id}, e
}
