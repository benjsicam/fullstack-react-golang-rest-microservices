package gateway

import (
	"encoding/json"
	"strconv"
)

func itoa(value int) string { return strconv.Itoa(value) }

func jsonMarshal(value any) ([]byte, error) { return json.Marshal(value) }
