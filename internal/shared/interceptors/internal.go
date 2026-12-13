package interceptors

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"
)

type internalError struct {
	cause error
}

func (e internalError) Error() string {
	return "internal error"
}

func (e internalError) Unwrap() error {
	return e.cause
}

func InternalError(cause error) error {
	return connect.NewError(connect.CodeInternal, internalError{cause: cause})
}

func failureDescription(err error) string {
	var internal internalError
	if errors.As(err, &internal) {
		return fmt.Sprintf("%s: %s", err, internal.cause)
	}

	return err.Error()
}
