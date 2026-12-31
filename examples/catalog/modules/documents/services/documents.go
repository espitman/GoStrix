package services

import (
	"context"
	"github.com/espitman/GoStrix/examples/catalog/modules/documents/types"
)

type Documents struct{}

func (Documents) List(ctx context.Context, in types.ListInput) ([]string, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	docs := []string{"Design", "Architecture"}
	return docs[:max(0, min(len(docs), in.Limit))], nil
}
