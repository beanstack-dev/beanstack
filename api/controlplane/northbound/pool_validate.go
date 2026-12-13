package northbound

import (
	"beanstack/internal/shared/violations"
)

func (req *CreatePoolRequest) Validate() error {
	var v violations.List

	if req.GetDriver() == nil {
		v.Add("driver", "must be set")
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
