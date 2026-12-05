package northbound

import (
	"fmt"

	"github.com/google/uuid"
)

func ParseIdAndName(id string, name string) (uuid.UUID, string, error) {
	var (
		resultId uuid.UUID
		err      error
	)

	if id == "" {
		resultId = uuid.New()
	} else {
		resultId, err = uuid.Parse(id)
		if err != nil {
			return uuid.Nil, "", fmt.Errorf("invalid UUID format for id: %s", id)
		}
	}

	resultName := name

	_, err = uuid.Parse(name)
	if err == nil { // it's a valid uuid
		if id != name { // it's not the resources own id
			return uuid.Nil, "", fmt.Errorf("names cannot be a uuid, unless its the resources own id: %s", name)
		}
	}

	if resultName == "" {
		resultName = resultId.String()
	}

	return resultId, resultName, nil
}
