package router

import (
	"encoding/json"
	"errors"
	"github.com/espitman/GoStrix/common/pipe"
	"io"
	"strings"
)

// ReadOperations extracts method/path pairs from an OpenAPI 3 JSON document.
// Resolve external path references before registration.
func ReadOperations(r io.Reader) (map[string]string, error) {
	var doc struct {
		Version string                                `json:"openapi"`
		Paths   map[string]map[string]json.RawMessage `json:"paths"`
	}
	b, e := io.ReadAll(io.LimitReader(r, 8<<20+1))
	if e != nil {
		return nil, e
	}
	if len(b) > 8<<20 || !pipe.SingleDocument(b) || json.Unmarshal(b, &doc) != nil || !strings.HasPrefix(doc.Version, "3.") || doc.Paths == nil {
		return nil, errors.New("invalid OpenAPI 3 document")
	}
	ops := map[string]string{}
	seen := map[string]bool{}
	for path, entry := range doc.Paths {
		if !strings.HasPrefix(path, "/") {
			return nil, errors.New("invalid OpenAPI path")
		}
		for method, raw := range entry {
			switch method {
			case "parameters", "summary", "description", "servers":
				continue
			case "get", "head", "post", "put", "patch", "delete", "options":
			default:
				if strings.HasPrefix(method, "x-") {
					continue
				}
				return nil, errors.New("unsupported OpenAPI path item")
			}
			var op struct {
				ID string `json:"operationId"`
			}
			if json.Unmarshal(raw, &op) != nil || op.ID == "" || seen[op.ID] {
				return nil, errors.New("missing or duplicate operationId")
			}
			seen[op.ID] = true
			ops[strings.ToUpper(method)+" "+path] = op.ID
		}
	}
	return ops, nil
}
