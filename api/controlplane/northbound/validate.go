package northbound

import (
	"errors"

	"github.com/google/uuid"
)

func validateEnumValue(value int32, names map[int32]string, kind string) error {
	if value == 0 {
		return errors.New("must be specified")
	}

	_, known := names[value]
	if !known {
		return errors.New("must be a known " + kind)
	}

	return nil
}

func validateID(id string) error {
	if id == "" {
		return nil
	}

	_, err := uuid.Parse(id)
	if err != nil {
		return errors.New("must be a valid uuid")
	}

	return nil
}

func validateName(name string, id string) error {
	_, err := uuid.Parse(name)
	if err == nil && name != id {
		return errors.New("must not be a uuid other than id")
	}

	return nil
}
