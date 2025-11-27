package pointer

func To[T any](t T) *T {
	return &t
}

func DerefOrZero[T any](t *T) T {
	if t == nil {
		var zero T
		return zero
	}

	return *t
}
