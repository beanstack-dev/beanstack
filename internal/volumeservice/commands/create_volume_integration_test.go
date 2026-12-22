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

var _ = Describe("creating a volume", func() {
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

	createVolume := func(sizeBytes uint64, content models.VolumeContent) (commands.CreateVolumeResult, error) {
		return commands.NewCreateVolumeHandler(directory).Handle(context.Background(), commands.CreateVolumeCommand{
			VolumeID:  volumeID,
			PoolID:    poolID,
			SizeBytes: sizeBytes,
			Content:   content,
		})
	}

	It("makes a file of the size for a block volume", func() {
		result, err := createVolume(4096, models.VolumeContentBlock)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Path).To(Equal(models.VolumePath(directory, poolID, volumeID)))
		stat, err := os.Stat(result.Path)
		Expect(err).NotTo(HaveOccurred())
		Expect(stat.Mode().IsRegular()).To(BeTrue())
		Expect(stat.Size()).To(Equal(int64(4096)))
		Expect(stat.Mode().Perm() & 0o007).To(BeZero())
	})

	It("makes a directory for a filesystem volume", func() {
		result, err := createVolume(4096, models.VolumeContentFilesystem)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Path).To(BeADirectory())
	})

	DescribeTable("succeeds again for a volume that is already there",
		func(content models.VolumeContent) {
			_, err := createVolume(4096, content)
			Expect(err).NotTo(HaveOccurred())

			_, err = createVolume(4096, content)

			Expect(err).NotTo(HaveOccurred())
		},
		Entry("a block volume", models.VolumeContentBlock),
		Entry("a filesystem volume", models.VolumeContentFilesystem),
	)

	DescribeTable("succeeds for every caller that creates the same volume at once",
		func(content models.VolumeContent) {
			const callers = 16

			for range 200 {
				volumeID = uuid.New()
				start := make(chan struct{})
				results := make(chan error, callers)

				for range callers {
					go func() {
						<-start

						_, err := createVolume(1<<20, content)
						results <- err
					}()
				}

				close(start)

				for range callers {
					Expect(<-results).To(Succeed())
				}
			}
		},
		Entry("a block volume", models.VolumeContentBlock),
		Entry("a filesystem volume", models.VolumeContentFilesystem),
	)

	It("lets only one size win when callers ask for different ones at once", func() {
		for range 200 {
			volumeID = uuid.New()
			start := make(chan struct{})
			results := make(chan error, 2)

			for _, sizeBytes := range []uint64{4096, 8192} {
				go func() {
					<-start

					_, err := createVolume(sizeBytes, models.VolumeContentBlock)
					results <- err
				}()
			}

			close(start)

			Expect([]error{<-results, <-results}).To(And(ContainElement(Succeed()), ContainElement(MatchError(ContainSubstring("already exists")))))
		}
	})

	It("leaves nothing but the volume behind", func() {
		_, err := createVolume(4096, models.VolumeContentBlock)
		Expect(err).NotTo(HaveOccurred())
		_, err = createVolume(4096, models.VolumeContentBlock)
		Expect(err).NotTo(HaveOccurred())

		entries, err := os.ReadDir(filepath.Join(directory, poolID.String()))

		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(HaveLen(1))
	})

	DescribeTable("refuses a volume that is already there in another shape",
		func(first models.VolumeContent, sizeBytes uint64, second models.VolumeContent) {
			_, err := createVolume(4096, first)
			Expect(err).NotTo(HaveOccurred())

			_, err = createVolume(sizeBytes, second)

			Expect(err).To(MatchError(ContainSubstring("already exists")))
		},
		Entry("another size", models.VolumeContentBlock, uint64(8192), models.VolumeContentBlock),
		Entry("block over filesystem", models.VolumeContentFilesystem, uint64(4096), models.VolumeContentBlock),
		Entry("filesystem over block", models.VolumeContentBlock, uint64(4096), models.VolumeContentFilesystem),
	)

	It("refuses content it does not know", func() {
		_, err := createVolume(4096, "unknown")

		Expect(err).To(MatchError(ContainSubstring("unknown volume content")))
	})
})
