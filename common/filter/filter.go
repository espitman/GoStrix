package filter

import (
	"context"
	"github.com/espitman/GoStrix/common/dto/response"
)

type Failure struct {
	Status int
	Error  response.Error
}
type ExceptionFilter interface {
	Match(error) bool
	Map(context.Context, error) Failure
}
