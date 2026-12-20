package terminal

import (
	"beanstack/internal/shared/violations"
	"math"
)

func (req *TerminalServerStartedRequest) Validate() error {
	var v violations.List

	v.RequireUUID("instance_id", req.GetInstanceId())

	if req.GetPort() < 1 || req.GetPort() > math.MaxUint16 {
		v.Add("port", "must be between 1 and 65535")
	}

	return v.Err()
}
