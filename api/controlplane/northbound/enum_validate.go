package northbound

import "errors"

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
