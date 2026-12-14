package northbound

import (
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

func ParseIDAndName(id string, name string) (uuid.UUID, string, error) {
	var (
		resultID uuid.UUID
		err      error
	)

	if id == "" {
		resultID = uuid.New()
	} else {
		resultID, err = uuid.Parse(id)
		if err != nil {
			return uuid.Nil, "", connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("invalid UUID format for id: %s", id))
		}
	}

	resultName := name

	_, err = uuid.Parse(name)
	if err == nil { // it's a valid uuid
		if id != name { // it's not the resources own id
			return uuid.Nil, "", connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("names cannot be a uuid, unless its the resources own id: %s", name))
		}
	}

	if resultName == "" {
		resultName = resultID.String()
	}

	return resultID, resultName, nil
}
