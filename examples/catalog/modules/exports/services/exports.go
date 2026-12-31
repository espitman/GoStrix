package services

import (
	"context"
	"errors"
	"github.com/espitman/GoStrix/examples/catalog/modules/exports/types"
)

type Repository interface {
	Submit(context.Context, types.Submission) (string, error)
}
type Service struct{ Repo Repository }

var ErrInvalid = errors.New("incomplete export request")

func (s Service) Create(ctx context.Context, v types.Submission) (string, error) {
	if v.Account == "" || v.Tenant == "" || v.Document == "" || v.Intent == "" || v.Attempt == "" {
		return "", ErrInvalid
	}
	return s.Repo.Submit(ctx, v)
}
