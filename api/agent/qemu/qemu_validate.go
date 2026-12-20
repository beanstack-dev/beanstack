package qemu

import (
	"beanstack/internal/shared/violations"
	"fmt"
)

func (req *NotifyVMStartedRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())

	return v.Err()
}

func (req *NotifyVMStoppedRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())

	return v.Err()
}

func (req *NotifyVMRestartedRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())

	return v.Err()
}

func (req *QemuManagerRestartedRequest) Validate() error {
	var v violations.List

	for index, id := range req.GetKnownVmIds() {
		v.RequireUUID(fmt.Sprintf("known_vm_ids[%d]", index), id)
	}

	return v.Err()
}
