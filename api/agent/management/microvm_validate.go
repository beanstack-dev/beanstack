package management

import (
	"beanstack/api/types"
	"beanstack/internal/shared/violations"
)

func (req *CreateMicroVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("micro_vm_id", req.GetMicroVmId())
	v.RequireNotEmpty("image", req.GetImage())
	v.RequireNotEmpty("kernel", req.GetKernel())
	v.RequireNotEmpty("serial_number", req.GetSerialNumber())
	v.RequireSpecifiedEnum("init_mode", int32(req.GetInitMode()), types.InitMode_name)
	addMachineSpec(&v, req.GetMachineSpec())
	addNetworkInfos(&v, req.GetNetworks())

	return v.Err()
}

func (req *ModifyMicroVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("micro_vm_id", req.GetMicroVmId())

	return v.Err()
}

func (req *StartMicroVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("micro_vm_id", req.GetMicroVmId())
	addVolumeInfos(&v, req.GetVolumes())

	return v.Err()
}

func (req *StopMicroVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("micro_vm_id", req.GetMicroVmId())

	return v.Err()
}

func (req *RestartMicroVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("micro_vm_id", req.GetMicroVmId())

	return v.Err()
}

func (req *DeleteMicroVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("micro_vm_id", req.GetMicroVmId())

	return v.Err()
}

func (req *OpenMicrovmSerialConsoleRequest) Validate() error {
	var v violations.List

	v.RequireUUID("instance_id", req.GetInstanceId())

	return v.Err()
}

func (req *GetMicroVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("micro_vm_id", req.GetMicroVmId())

	return v.Err()
}
