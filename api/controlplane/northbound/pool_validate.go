package northbound

import (
	"beanstack/internal/shared/interceptors"
)

func (req *CreatePoolRequest) Validate() error {
	var v interceptors.Violations

	if req.GetDriver() == nil {
		v.Add("driver", "must be set")
	}

	return v.Err()
}
