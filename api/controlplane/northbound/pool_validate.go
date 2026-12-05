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
