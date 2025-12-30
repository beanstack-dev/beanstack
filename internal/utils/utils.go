package utils

import (
	"beanstack/internal/shared/logging"
)

// IgnoreError runs a function that returns an error and discards the error without handling or logging it.
func IgnoreError(f func() error) {
	_ = f()
}

func PanicOnError(f func() error) {
	err := f()
	if err != nil {
		logging.Logger.Panicf("encountered error: %s", err)
	}
}
