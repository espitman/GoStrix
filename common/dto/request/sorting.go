package request

type Sorting struct {
	Field      string `json:"field"`
	Descending bool   `json:"descending"`
}
