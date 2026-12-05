package app

import (
	"context"
	"encoding/json"
)

func testCtx() context.Context { return context.Background() }

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }
