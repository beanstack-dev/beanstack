package northbound

import (
	"beanstack/internal/shared/violations"
)

func (req *CreatePoolRequest) Validate() error {
	var v violations.List

	err := validateID(req.GetId())
	if err != nil {
		v.Add("id", err.Error())
	}

	err = validateName(req.GetName(), req.GetId())
	if err != nil {
		v.Add("name", err.Error())
	}

	if req.GetDriver() == nil {
		v.Add("driver", "must be specified")
	}

	return v.Err()
}

func (req *DeletePoolRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *InspectPoolRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}
