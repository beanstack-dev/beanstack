package volumeservice

import (
	"beanstack/api/types"
	"beanstack/internal/shared/violations"
)

func (req *CreateVolumeRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())
	v.RequireUUID("pool_id", req.GetPoolId())
	v.RequirePositive("size_bytes", req.GetSizeBytes())
	v.RequireSpecifiedEnum("content", int32(req.GetContent()), types.VolumeContent_name)

	return v.Err()
}

func (req *DeleteVolumeRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())
	v.RequireUUID("pool_id", req.GetPoolId())

	return v.Err()
}

func (req *GetVolumeRequest) Validate() error {
	var v violations.List

	v.RequireUUID("id", req.GetId())
	v.RequireUUID("pool_id", req.GetPoolId())

	return v.Err()
}
