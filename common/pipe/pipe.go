package pipe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/espitman/GoStrix/common/exception"
	"github.com/go-playground/validator/v10"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

type Input struct {
	Params map[string]string
	Query  url.Values
	Header http.Header
	Body   io.Reader
}
type Pipe[I any] func(context.Context, Input) (I, error)
type Validate[I any] func(context.Context, I) error

func (i Input) Single(k string) (string, error) {
	if len(i.Query[k]) > 1 {
		return "", exception.HTTP(400)
	}
	return i.Query.Get(k), nil
}
func unique(d *json.Decoder, depth int) bool {
	if depth > 128 {
		return false
	}
	t, e := d.Token()
	if e != nil {
		return false
	}
	if t != json.Delim('{') && t != json.Delim('[') {
		return true
	}
	seen := map[string]bool{}
	for d.More() {
		if t == json.Delim('{') {
			k, e := d.Token()
			if e != nil {
				return false
			}
			s, ok := k.(string)
			if !ok {
				return false
			}
			s = strings.ToLower(s)
			if seen[s] {
				return false
			}
			seen[s] = true
		}
		if !unique(d, depth+1) {
			return false
		}
	}
	_, e = d.Token()
	return e == nil
}
func JSON[I any](v *validator.Validate) Pipe[I] {
	return func(ctx context.Context, i Input) (I, error) {
		var x I
		typ, _, _ := mime.ParseMediaType(i.Header.Get("Content-Type"))
		if typ != "application/json" {
			return x, exception.HTTP(415)
		}
		b, e := io.ReadAll(i.Body)
		if e != nil {
			var too *http.MaxBytesError
			if errors.As(e, &too) {
				return x, exception.HTTP(413)
			}
			return x, exception.HTTP(400)
		}
		if !SingleDocument(b) {
			return x, exception.HTTP(400)
		}
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if d.Decode(&x) != nil {
			return x, exception.HTTP(400)
		}
		if v != nil {
			if err := v.StructCtx(ctx, x); err != nil {
				return x, validationError(x, err)
			}
		}
		return x, nil
	}
}

// SingleDocument checks the entire UTF-8 input for one non-null JSON value and unique keys.
func SingleDocument(b []byte) bool {
	if !utf8.Valid(b) || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if !unique(d, 0) {
		return false
	}
	_, e := d.Token()
	return e == io.EOF
}
