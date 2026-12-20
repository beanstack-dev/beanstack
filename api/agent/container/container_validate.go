package container

import "beanstack/internal/shared/violations"

func (req *NotifyContainerStartedRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())

	return v.Err()
}

func (req *NotifyContainerStoppedRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())

	return v.Err()
}

func (req *NotifyContainerRestartedRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())

	return v.Err()
}
