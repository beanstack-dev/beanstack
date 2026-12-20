package microvm

import "beanstack/internal/shared/violations"

func (req *NotifyMicroVMStartedRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())

	return v.Err()
}

func (req *NotifyMicroVMStoppedRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())

	return v.Err()
}

func (req *NotifyMicroVMRestartedRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())

	return v.Err()
}
