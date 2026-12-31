package request

type Create struct {
	Document string `json:"document" validate:"required,min=1,max=100"`
}
