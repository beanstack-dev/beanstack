package northbound

import (
	"beanstack/api/types"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImageMetadataAcceptsAKnownTypeWithAnInitModeItAllows(t *testing.T) {
	t.Parallel()

	tests := map[string]*ImageMetadata{
		"vm": {
			Type:     ImageType_IMAGE_TYPE_VM,
			InitMode: types.InitMode_INIT_MODE_IMAGE,
		},
		"microvm kernel": {
			Type:     ImageType_IMAGE_TYPE_MICROVM_KERNEL,
			InitMode: types.InitMode_INIT_MODE_IMAGE,
		},
		"container": {
			Type:     ImageType_IMAGE_TYPE_CONTAINER,
			InitMode: types.InitMode_INIT_MODE_IMAGE,
		},
		"microvm rootfs with its own init": {
			Type:     ImageType_IMAGE_TYPE_MICROVM_ROOTFS,
			InitMode: types.InitMode_INIT_MODE_IMAGE,
		},
		"microvm rootfs with beanstack's init": {
			Type:     ImageType_IMAGE_TYPE_MICROVM_ROOTFS,
			InitMode: types.InitMode_INIT_MODE_BEANSTACK,
		},
	}

	for name, metadata := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			metadataViolations := validateImageMetadata(metadata, "")
			err := metadataViolations.Err()

			// assert
			assert.NoError(t, err)
		})
	}
}

func TestImageMetadataRefusesAnInvalidTypeOrInitMode(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		metadata    *ImageMetadata
		field       string
		description string
	}{
		"unspecified type": {
			metadata: &ImageMetadata{
				Type:     ImageType_IMAGE_TYPE_UNSPECIFIED,
				InitMode: types.InitMode_INIT_MODE_IMAGE,
			},
			field:       "type",
			description: "must be specified",
		},
		"unknown type": {
			metadata: &ImageMetadata{
				Type:     ImageType(99),
				InitMode: types.InitMode_INIT_MODE_IMAGE,
			},
			field:       "type",
			description: "must be a known image type",
		},
		"unspecified init mode": {
			metadata: &ImageMetadata{
				Type:     ImageType_IMAGE_TYPE_CONTAINER,
				InitMode: types.InitMode_INIT_MODE_UNSPECIFIED,
			},
			field:       "init_mode",
			description: "must be specified",
		},
		"unknown init mode": {
			metadata: &ImageMetadata{
				Type:     ImageType_IMAGE_TYPE_CONTAINER,
				InitMode: types.InitMode(99),
			},
			field:       "init_mode",
			description: "must be a known init mode",
		},
		"beanstack's init for an image that is not a microvm rootfs": {
			metadata: &ImageMetadata{
				Type:     ImageType_IMAGE_TYPE_CONTAINER,
				InitMode: types.InitMode_INIT_MODE_BEANSTACK,
			},
			field:       "init_mode",
			description: "must not be beanstack for images other than microvm rootfs",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			metadataViolations := validateImageMetadata(test.metadata, "")
			err := metadataViolations.Err()

			// assert
			require.Error(t, err)
			assert.Equal(t, map[string]string{test.field: test.description}, fieldViolations(t, err))
		})
	}
}

func TestCreateImageFromURLRequestChecksItsMetadata(t *testing.T) {
	t.Parallel()

	// arrange
	req := &CreateImageFromURLRequest{
		Metadata: &ImageMetadata{
			Type:     ImageType_IMAGE_TYPE_UNSPECIFIED,
			InitMode: types.InitMode_INIT_MODE_IMAGE,
		},
		Source: "oci://alpine",
	}

	// act
	err := req.Validate()

	// assert
	require.Error(t, err)
	assert.Equal(t, map[string]string{"metadata.type": "must be specified"}, fieldViolations(t, err))
}

func TestCreateImageFromUploadRequestChecksTheMetadataOfItsFirstMessage(t *testing.T) {
	t.Parallel()

	// arrange
	req := &CreateImageFromUploadRequest{
		Metadata: &ImageMetadata{
			Type:     ImageType_IMAGE_TYPE_UNSPECIFIED,
			InitMode: types.InitMode_INIT_MODE_IMAGE,
		},
	}

	// act
	err := req.Validate()

	// assert
	require.Error(t, err)
	assert.Equal(t, map[string]string{"metadata.type": "must be specified"}, fieldViolations(t, err))
}

func TestCreateImageFromUploadRequestAcceptsAChunkWithoutMetadata(t *testing.T) {
	t.Parallel()

	// arrange
	req := &CreateImageFromUploadRequest{Data: []byte("chunk")}

	// act
	err := req.Validate()

	// assert
	assert.NoError(t, err)
}
