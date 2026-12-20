package management

import (
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

func parseID(rawID string, fieldName string) (uuid.UUID, error) {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return uuid.Nil, invalidArgument("%s %q is not a uuid", fieldName, rawID)
	}

	return id, nil
}

func invalidArgument(format string, arguments ...any) error {
	return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf(format, arguments...))
}

func unimplemented(operation string) error {
	return connect.NewError(connect.CodeUnimplemented, fmt.Errorf("%s is not supported yet", operation))
}
