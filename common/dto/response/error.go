package response

type Error struct {
	Code      string  `json:"code"`
	RequestID string  `json:"request_id"`
	Fields    []Field `json:"fields,omitempty"`
	Retryable *bool   `json:"retryable,omitempty"`
}
