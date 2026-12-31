package pipe

import (
	"bytes"
	"encoding/json"
)

// Optional distinguishes an absent property from explicit null and a zero value.
// Decode into a new DTO for every request.
type Optional[T any] struct {
	Present, Null bool
	Value         T
}

func (o *Optional[T]) UnmarshalJSON(b []byte) error {
	*o = Optional[T]{Present: true, Null: bytes.Equal(b, []byte("null"))}
	if o.Null {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(&o.Value)
}
