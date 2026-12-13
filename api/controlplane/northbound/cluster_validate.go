package northbound

import (
	"beanstack/internal/shared/violations"
	"encoding/hex"
)

func (req *JoinWorkerNodeRequest) Validate() error {
	var v violations.List

	if req.GetNodeHost() == "" {
		v.Add("node_host", "must not be empty")
	}

	if req.GetNodePort() < 0 || req.GetNodePort() > 65535 {
		v.Add("node_port", "must be between 1 and 65535, or 0 for the default bootstrap port")
	}

	_, err := hex.DecodeString(req.GetNodeFingerprint())
	if err != nil {
		v.Add("node_fingerprint", "must be hex")
	}

	return v.Err()
}

func (req *NodeHealthCheckRequest) Validate() error {
	var v violations.List

	if req.GetNodeId() == "" {
		v.Add("node_id", "must not be empty")
	}

	return v.Err()
}

func (req *NodeSQLRequest) Validate() error {
	var v violations.List

	if req.GetNodeId() == "" {
		v.Add("node_id", "must not be empty")
	}

	if req.GetQuery().GetQuery() == "" {
		v.Add("query.query", "must not be empty")
	}

	return v.Err()
}

func (req *ControlPlaneSQLRequest) Validate() error {
	var v violations.List

	if req.GetQuery().GetQuery() == "" {
		v.Add("query.query", "must not be empty")
	}

	return v.Err()
}
