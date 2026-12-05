package download

import (
	"testing"

	"github.com/opencontainers/go-digest"
	ociSpecs "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
)

const validDigest = digest.Digest("sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")

func TestValidateManifestDigestsAcceptsWellFormedDigests(t *testing.T) {
	t.Parallel()

	// arrange
	manifest := &ociSpecs.Manifest{
		Config: ociSpecs.Descriptor{Digest: validDigest},
		Layers: []ociSpecs.Descriptor{{Digest: validDigest}, {Digest: validDigest}},
	}

	// act
	err := validateManifestDigests(manifest)

	// assert
	assert.NoError(t, err)
}

func TestValidateManifestDigestsRefusesMalformedDigests(t *testing.T) {
	t.Parallel()

	cases := map[string]*ociSpecs.Manifest{
		"a config digest that climbs out of a directory": {
			Config: ociSpecs.Descriptor{Digest: "sha256:../../etc/cron.d/x"},
		},
		"a layer digest that climbs out of a directory": {
			Config: ociSpecs.Descriptor{Digest: validDigest},
			Layers: []ociSpecs.Descriptor{{Digest: validDigest}, {Digest: "sha256:../../etc/cron.d/x"}},
		},
		"a layer digest with an unknown algorithm": {
			Config: ociSpecs.Descriptor{Digest: validDigest},
			Layers: []ociSpecs.Descriptor{{Digest: "md5:d41d8cd98f00b204e9800998ecf8427e"}},
		},
	}

	for description, manifest := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			err := validateManifestDigests(manifest)

			// assert
			assert.Error(t, err)
		})
	}
}
