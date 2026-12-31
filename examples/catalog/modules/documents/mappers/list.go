package mappers

import (
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/dto/request"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/dto/response"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/types"
	"slices"
)

func Input(v request.List) types.ListInput { return types.ListInput{Limit: v.Limit} }
func Output(v []string) response.List      { return slices.Clone(v) }
