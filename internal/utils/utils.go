package utils

import "fmt"

// IgnoreError runs a function that returns an error and discards the error without handling or logging it.
func IgnoreError(f func() error) {
	_ = f()
}

func PanicOnError(f func() error) {
	err := f()
	if err != nil {
		panic(fmt.Errorf("encountered error: %w", err))
	}
}
