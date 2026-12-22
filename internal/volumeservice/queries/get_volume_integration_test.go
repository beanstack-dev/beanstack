//go:build integration

package queries_test

import (
	"beanstack/internal/volumeservice/models"
	"beanstack/internal/volumeservice/queries"
	"context"
	"os"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("getting a volume", func() {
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

	getVolume := func() (queries.GetVolumeResult, error) {
		return queries.NewGetVolumeHandler(directory).Handle(context.Background(), queries.GetVolumeQuery{VolumeID: volumeID, PoolID: poolID})
	}

	It("answers the path of the volume", func() {
		path := models.VolumePath(directory, poolID, volumeID)
		Expect(os.MkdirAll(path, 0o750)).To(Succeed())

		result, err := getVolume()

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Path).To(Equal(path))
	})

	It("answers that a volume which is not there is not found", func() {
		_, err := getVolume()

		Expect(err).To(MatchError(models.ErrVolumeNotFound))
	})
})
