package northbound

import (
	"github.com/google/uuid"
)

func ParseIdAndName(id string, name string) (uuid.UUID, string) {
	var resultId uuid.UUID
	if id == "" {
		resultId = uuid.New()
	} else {
		resultId = uuid.MustParse(id)
	}

	resultName := name
	if resultName == "" {
		resultName = resultId.String()
	}

	return resultId, resultName
}
