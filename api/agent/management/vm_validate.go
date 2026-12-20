package management

import "beanstack/internal/shared/violations"

func (req *CreateVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("vm_id", req.GetVmId())
	v.RequireNotEmpty("image", req.GetImage())
	v.RequireNotEmpty("serial_number", req.GetSerialNumber())
	addMachineSpec(&v, req.GetMachineSpec())
	addNetworkInfos(&v, req.GetNetworks())

	return v.Err()
}

func (req *ModifyVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("vm_id", req.GetVmId())

	return v.Err()
}

func (req *StartVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("vm_id", req.GetVmId())
	addVolumeInfos(&v, req.GetVolumes())

	return v.Err()
}

func (req *StopVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("vm_id", req.GetVmId())

	return v.Err()
}

func (req *RestartVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("vm_id", req.GetVmId())

	return v.Err()
}

func (req *DeleteVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("vm_id", req.GetVmId())

	return v.Err()
}

func (req *OpenVmSerialConsoleRequest) Validate() error {
	var v violations.List

	v.RequireUUID("instance_id", req.GetInstanceId())

	return v.Err()
}

func (req *GetVMRequest) Validate() error {
	var v violations.List

	v.RequireUUID("vm_id", req.GetVmId())

	return v.Err()
}
