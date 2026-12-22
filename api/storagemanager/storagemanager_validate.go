package storagemanager

import "beanstack/internal/shared/violations"

func (req *RealizeVolumeRequest) Validate() error {
	var v violations.List

	v.RequireUUID("volume_id", req.GetVolumeId())
	v.RequireUUID("pool_id", req.GetPoolId())

	if req.GetDriver() == nil {
		v.Add("driver", "must be set")
	}

	return v.Err()
}

func (req *ReleaseVolumeRequest) Validate() error {
	var v violations.List

	v.RequireUUID("volume_id", req.GetVolumeId())
	v.RequireUUID("pool_id", req.GetPoolId())

	if req.GetDriver() == nil {
		v.Add("driver", "must be set")
	}

	return v.Err()
}
