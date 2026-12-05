package northbound

import (
	"beanstack/api/types"
	"beanstack/internal/shared/violations"
)

func validateImageMetadata(metadata *ImageMetadata, prefix string) violations.List {
	var v violations.List

	if metadata.GetType() != ImageType_MicroVmRootFs && metadata.GetInitMode() == types.InitMode_InitBeanstack {
		v.Add(prefix+"init_mode", "must not be beanstack for images other than microvm rootfs")
	}

	return v
}

func (req *CreateImageFromUrlRequest) Validate() error {
	v := validateImageMetadata(req.GetMetadata(), "metadata.")

	return v.Err()
}

func (req *CreateImageFromUploadRequest) Validate() error {
	if req.GetMetadata() == nil {
		return nil
	}

	v := validateImageMetadata(req.GetMetadata(), "metadata.")

	return v.Err()
}
