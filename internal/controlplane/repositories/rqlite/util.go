package rqlite

func scanNullable[T any](v any) *T {
	if v == nil {
		return nil
	}

	vAsT := v.(T)

	return &vAsT
}
