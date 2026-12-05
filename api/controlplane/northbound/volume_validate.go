package northbound

import (
	"beanstack/api/types"
	"beanstack/internal/shared/violations"
	"math"
)

func (req *CreateVolumeRequest) Validate() error {
	var v violations.List

	if req.GetPool() == "" {
		v.Add("pool", "must be set")
	}

	if req.GetSizeBytes() == 0 {
		v.Add("size_bytes", "must be greater than 0")
	}

	if req.GetSizeBytes() > math.MaxInt64 {
		v.Add("size_bytes", "must be at most 8 EiB")
	}

	switch req.GetContent() {
	case types.VolumeContent_VolumeContentBlock, types.VolumeContent_VolumeContentFilesystem:
	default:
		v.Add("content", "must be a known volume content")
	}

	if req.GetContent() == types.VolumeContent_VolumeContentBlock && req.GetSizeBytes()%4096 != 0 {
		v.Add("size_bytes", "must be a multiple of 4096 for block volumes, decimal sizes like 1G are not, use binary units like 1Gi")
	}

	if len(req.GetSerial()) > 20 {
		v.Add("serial", "must be at most 20 bytes, the virtio-blk serial limit")
	}

	return v.Err()
}

func (req *AttachVolumeRequest) Validate() error {
	var v violations.List

	if req.GetVolume() == "" {
		v.Add("volume", "must be set")
	}

	if req.GetInstance() == "" {
		v.Add("instance", "must be set")
	}

	return v.Err()
}
