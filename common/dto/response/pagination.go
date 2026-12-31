package response

type Pagination[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next,omitempty"`
}
