package rqlite

import (
	"encoding/json"
	"strconv"
)

func scanNullable[T any](v any) *T {
	if v == nil {
		return nil
	}

	vAsT := v.(T)

	return &vAsT
}

func parseUint64(value any) (uint64, error) {
	parsed, err := strconv.ParseUint(value.(json.Number).String(), 10, 64)
	if err != nil {
		return 0, err
	}

	return parsed, nil
}

func parseUint32(value any) (uint32, error) {
	parsed, err := strconv.ParseUint(value.(json.Number).String(), 10, 32)
	if err != nil {
		return 0, err
	}

	return uint32(parsed), nil
}
