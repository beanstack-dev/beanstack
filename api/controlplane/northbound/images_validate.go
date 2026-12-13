package northbound

import (
	"beanstack/api/types"
	"beanstack/internal/shared/violations"
)

func validateImageMetadata(metadata *ImageMetadata, prefix string) violations.List {
	var v violations.List

	err := validateEnumValue(int32(metadata.GetType()), ImageType_name, "image type")
	if err != nil {
		v.Add(prefix+"type", err.Error())
	}

	err = validateEnumValue(int32(metadata.GetInitMode()), types.InitMode_name, "init mode")
	if err != nil {
		v.Add(prefix+"init_mode", err.Error())
	}

	if metadata.GetType() != ImageType_IMAGE_TYPE_MICROVM_ROOTFS && metadata.GetInitMode() == types.InitMode_INIT_MODE_BEANSTACK {
		v.Add(prefix+"init_mode", "must not be beanstack for images other than microvm rootfs")
	}

	return v
}

func (req *CreateImageFromURLRequest) Validate() error {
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

func (req *DeleteImageRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *RenameImageRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}
