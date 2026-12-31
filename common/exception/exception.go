package exception

import (
	"github.com/espitman/GoStrix/common/dto/response"
	"net/http"
	"strings"
)

type Error struct {
	Fields []response.Field
	Status int
	Code   string
	Cause  error
}

func (e *Error) Error() string { return e.Code }
func (e *Error) Unwrap() error { return e.Cause }
func HTTP(status int) error {
	code := strings.ReplaceAll(strings.ToUpper(http.StatusText(status)), " ", "_")
	switch status {
	case 401:
		code = "UNAUTHENTICATED"
	case 413:
		code = "BODY_TOO_LARGE"
	case 429:
		code = "RATE_LIMITED"
	case 500:
		code = "INTERNAL_ERROR"
	case 503:
		code = "UNAVAILABLE"
	}
	return &Error{Status: status, Code: code}
}
