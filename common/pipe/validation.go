package pipe

import (
	"errors"
	"github.com/espitman/GoStrix/common/dto/response"
	"github.com/espitman/GoStrix/common/exception"
	"github.com/go-playground/validator/v10"
	"reflect"
	"slices"
	"strings"
)

func validationError(input any, err error) error {
	var failures validator.ValidationErrors
	if !errors.As(err, &failures) {
		return exception.HTTP(500)
	}
	out := &exception.Error{Status: 422, Code: "VALIDATION_FAILED", Cause: err}
	for _, f := range failures {
		typ := reflect.TypeOf(input)
		var path []string
		for _, component := range strings.Split(f.StructNamespace(), ".")[1:] {
			for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Array {
				typ = typ.Elem()
			}
			if typ.Kind() != reflect.Struct {
				break
			}
			field, found := typ.FieldByName(strings.SplitN(component, "[", 2)[0])
			if !found {
				break
			}
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "-" {
				break
			}
			if name == "" {
				name = field.Name
			}
			path = append(path, name)
			typ = field.Type
		}
		if len(path) > 0 {
			out.Fields = append(out.Fields, response.Field{Name: strings.Join(path, "."), Code: strings.ToUpper(f.Tag())})
		}
	}
	slices.SortFunc(out.Fields, func(a, b response.Field) int {
		if a.Name == b.Name {
			return strings.Compare(a.Code, b.Code)
		}
		return strings.Compare(a.Name, b.Name)
	})
	out.Fields = slices.Compact(out.Fields)
	return out
}
