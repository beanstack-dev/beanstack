//go:build integration

package commands_test

import (
	"beanstack/internal/volumeservice/commands"
	"beanstack/internal/volumeservice/models"
	"context"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("deleting a volume", func() {
	var (
		directory string
		volumeID  uuid.UUID
		poolID    uuid.UUID
	)

	BeforeEach(func() {
		directory = GinkgoT().TempDir()
		volumeID = uuid.New()
		poolID = uuid.New()
	})

	deleteVolume := func() error {
		_, err := commands.NewDeleteVolumeHandler(directory).Handle(context.Background(), commands.DeleteVolumeCommand{VolumeID: volumeID, PoolID: poolID})

		return err
	}

	It("removes the volume with what is in it", func() {
		path := models.VolumePath(directory, poolID, volumeID)
		Expect(os.MkdirAll(path, 0o750)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(path, "file"), []byte("data"), 0o600)).To(Succeed())

		Expect(deleteVolume()).To(Succeed())

		Expect(path).NotTo(BeAnExistingFile())
	})

	It("succeeds for a volume that is not there", func() {
		Expect(deleteVolume()).To(Succeed())
	})
})
