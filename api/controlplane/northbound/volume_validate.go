package northbound

import (
	"beanstack/api/types"
	"beanstack/internal/shared/violations"
	"math"
)

func (req *CreateVolumeRequest) Validate() error {
	var v violations.List

	err := validateID(req.GetId())
	if err != nil {
		v.Add("id", err.Error())
	}

	err = validateName(req.GetName(), req.GetId())
	if err != nil {
		v.Add("name", err.Error())
	}

	if req.GetPool() == "" {
		v.Add("pool", "must not be empty")
	}

	if req.GetSizeBytes() == 0 {
		v.Add("size_bytes", "must be greater than 0")
	}

	if req.GetSizeBytes() > math.MaxInt64 {
		v.Add("size_bytes", "must be at most 8 EiB")
	}

	err = validateEnumValue(int32(req.GetContent()), types.VolumeContent_name, "volume content")
	if err != nil {
		v.Add("content", err.Error())
	}

	if req.GetContent() == types.VolumeContent_VOLUME_CONTENT_BLOCK && req.GetSizeBytes()%4096 != 0 {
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
		v.Add("volume", "must not be empty")
	}

	if req.GetInstance() == "" {
		v.Add("instance", "must not be empty")
	}

	return v.Err()
}

func (req *DeleteVolumeRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *InspectVolumeRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *DetachVolumeRequest) Validate() error {
	var v violations.List

	if req.GetVolume() == "" {
		v.Add("volume", "must not be empty")
	}

	return v.Err()
}
