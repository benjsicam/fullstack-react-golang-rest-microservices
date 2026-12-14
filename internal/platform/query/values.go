package query

import (
	"encoding/json"
	"math"
	"time"

	"github.com/google/uuid"
)

// convert is a JSON value as a parameter of a field's type, or an Error when it is not of that type.
func convert(t Type, value any) (any, error) {
	switch t {
	case String:
		if text, ok := value.(string); ok {
			return text, nil
		}
	case UUID:
		if text, ok := value.(string); ok {
			if id, err := uuid.Parse(text); err == nil {
				return id, nil
			}
		}
	case Int:
		if number, ok := value.(json.Number); ok {
			if integer, err := number.Int64(); err == nil && integer >= math.MinInt32 && integer <= math.MaxInt32 {
				return int32(integer), nil
			}
		}
	case Bool:
		if boolean, ok := value.(bool); ok {
			return boolean, nil
		}
	case DateTime:
		if text, ok := value.(string); ok {
			if instant, err := time.Parse(time.RFC3339Nano, text); err == nil {
				return instant, nil
			}
		}
	}

	return nil, invalid(MsgInvalidQuery)
}
