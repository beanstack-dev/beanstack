package southbound

import (
	"beanstack/internal/shared/violations"

	"github.com/google/uuid"
)

func (req *ClaimVipRequest) Validate() error {
	var v violations.List

	if _, err := uuid.Parse(req.GetRequestingInstanceId()); err != nil {
		v.Add("requesting_instance_id", "must be a valid uuid")
	}

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}
