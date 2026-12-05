package hooks

import (
	"encoding/json"
	"io"
	"net/http"
)

func jsonDecodeHelper(r *http.Request, v any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
