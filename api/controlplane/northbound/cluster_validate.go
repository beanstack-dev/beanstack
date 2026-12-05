package northbound

import (
	"beanstack/internal/shared/violations"
)

func (req *JoinWorkerNodeRequest) Validate() error {
	var v violations.List

	if req.GetNodeHost() == "" {
		v.Add("node_host", "must be set")
	}

	if req.GetNodePort() < 0 || req.GetNodePort() > 65535 {
		v.Add("node_port", "must be between 1 and 65535, or 0 for the default bootstrap port")
	}

	return v.Err()
}
