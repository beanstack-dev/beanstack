package management

import "beanstack/internal/shared/violations"

func (req *CreateContainerRequest) Validate() error {
	var v violations.List

	v.RequireUUID("container_id", req.GetContainerId())
	v.RequireNotEmpty("image", req.GetImage())
	v.RequireNotEmpty("serial_number", req.GetSerialNumber())
	addNetworkInfos(&v, req.GetNetworks())
	addVolumeInfos(&v, req.GetVolumes())

	return v.Err()
}

func (req *ModifyContainerRequest) Validate() error {
	var v violations.List

	v.RequireUUID("container_id", req.GetContainerId())

	return v.Err()
}

func (req *StartContainerRequest) Validate() error {
	var v violations.List

	v.RequireUUID("container_id", req.GetContainerId())
	addVolumeInfos(&v, req.GetVolumes())

	return v.Err()
}

func (req *StopContainerRequest) Validate() error {
	var v violations.List

	v.RequireUUID("container_id", req.GetContainerId())

	return v.Err()
}

func (req *RestartContainerRequest) Validate() error {
	var v violations.List

	v.RequireUUID("container_id", req.GetContainerId())

	return v.Err()
}

func (req *DeleteContainerRequest) Validate() error {
	var v violations.List

	v.RequireUUID("container_id", req.GetContainerId())

	return v.Err()
}

func (req *OpenContainerConsoleRequest) Validate() error {
	var v violations.List

	v.RequireUUID("instance_id", req.GetInstanceId())

	return v.Err()
}

func (req *GetContainerRequest) Validate() error {
	var v violations.List

	v.RequireUUID("container_id", req.GetContainerId())

	return v.Err()
}
