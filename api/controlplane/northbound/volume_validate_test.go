package northbound

import (
	"beanstack/api/types"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateVolumeRequestAcceptsEveryKnownContent(t *testing.T) {
	t.Parallel()

	tests := map[string]*CreateVolumeRequest{
		"block":      {Pool: "pool", SizeBytes: 4096, Content: types.VolumeContent_VOLUME_CONTENT_BLOCK},
		"filesystem": {Pool: "pool", SizeBytes: 4096, Content: types.VolumeContent_VOLUME_CONTENT_FILESYSTEM},
	}

	for name, req := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			err := req.Validate()

			// assert
			assert.NoError(t, err)
		})
	}
}

func TestCreateVolumeRequestRefusesAnInvalidContent(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		req         *CreateVolumeRequest
		description string
	}{
		"unspecified": {
			req:         &CreateVolumeRequest{Pool: "pool", SizeBytes: 4096, Content: types.VolumeContent_VOLUME_CONTENT_UNSPECIFIED},
			description: "must be specified",
		},
		"unknown": {
			req:         &CreateVolumeRequest{Pool: "pool", SizeBytes: 4096, Content: types.VolumeContent(99)},
			description: "must be a known volume content",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			err := test.req.Validate()

			// assert
			require.Error(t, err)
			assert.Equal(t, map[string]string{"content": test.description}, fieldViolations(t, err))
		})
	}
}
