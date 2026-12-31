package controllers

import (
	"context"
	"github.com/espitman/GoStrix/common/exception"
	"github.com/espitman/GoStrix/common/guard"
	"github.com/espitman/GoStrix/common/pipe"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/dto/request"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/dto/response"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/mappers"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/services"
	"github.com/espitman/GoStrix/router"
	"strconv"
)

type Documents struct{ Service services.Documents }

func parse(ctx context.Context, in pipe.Input) (request.List, error) {
	if len(in.Query) == 0 {
		return request.List{Limit: 2}, nil
	}
	v, e := in.Single("limit")
	if e != nil {
		return request.List{}, e
	}
	n, e := strconv.Atoi(v)
	if e != nil || n < 1 || n > 2 || len(in.Query) != 1 {
		return request.List{}, exception.HTTP(400)
	}
	return request.List{Limit: n}, nil
}
func (d Documents) List(ctx context.Context, in request.List) (response.List, error) {
	rows, e := d.Service.List(ctx, mappers.Input(in))
	if e != nil {
		return nil, e
	}
	return mappers.Output(rows), nil
}
func (d Documents) Register(r *router.Registry, auth guard.Guard) error {
	spec := router.Spec{Method: "GET", Path: "/documents", Operation: "documents.list", Version: "v1", Access: router.Public}
	if auth != nil {
		spec.Access = router.Authenticated
		spec.Permissions = []string{"documents.read"}
		spec.Policies.Guards = []guard.Guard{auth}
	}
	return router.Register(r.Group("/v1", router.Policies{}), spec, parse, d.List)
}
