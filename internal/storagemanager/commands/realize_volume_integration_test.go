//go:build integration

package commands_test

import (
	"beanstack/internal/storagemanager/commands"
	"beanstack/internal/storagemanager/integrationtest"
	"beanstack/internal/storagemanager/models"
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("realizing a volume", func() {
	var (
		volumeService *integrationtest.VolumeService
		ctx           context.Context
	)

	BeforeEach(func() {
		volumeService = startVolumeService()
		ctx = context.Background()
	})

	realizeVolume := func(command commands.RealizeVolumeCommand) (commands.RealizeVolumeResult, error) {
		return commands.NewRealizeVolumeHandler(volumeService.Endpoints()).Handle(ctx, command)
	}

	It("answers the path the volume service has the volume at", func() {
		volumeID := uuid.New()
		poolID := uuid.New()

		result, err := realizeVolume(commands.RealizeVolumeCommand{VolumeID: volumeID, PoolID: poolID, Driver: models.VolumeDriverLocal})

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Path).To(Equal(integrationtest.VolumePath))

		requests := volumeService.RequestedVolumes()
		Expect(requests).To(HaveLen(1))
		Expect(requests[0].GetId()).To(Equal(volumeID.String()))
		Expect(requests[0].GetPoolId()).To(Equal(poolID.String()))
	})

	It("passes on the refusal of the volume service", func() {
		volumeService.Refuse(connect.NewError(connect.CodeInternal, errors.New("no")))

		_, err := realizeVolume(commands.RealizeVolumeCommand{Driver: models.VolumeDriverLocal})

		Expect(err).To(HaveOccurred())
		Expect(err).NotTo(MatchError(models.ErrVolumeServiceUnavailable))
	})

	It("answers that a volume the volume service does not have is not found", func() {
		volumeService.Refuse(connect.NewError(connect.CodeNotFound, errors.New("volume not found")))

		_, err := realizeVolume(commands.RealizeVolumeCommand{Driver: models.VolumeDriverLocal})

		Expect(err).To(MatchError(models.ErrVolumeNotFound))
	})

	It("answers that the volume service is unavailable when it is not running", func() {
		volumeService.Stop()

		_, err := realizeVolume(commands.RealizeVolumeCommand{Driver: models.VolumeDriverLocal})

		Expect(err).To(MatchError(models.ErrVolumeServiceUnavailable))
	})

	It("refuses a driver it does not know", func() {
		_, err := realizeVolume(commands.RealizeVolumeCommand{Driver: "unknown"})

		Expect(err).To(MatchError(ContainSubstring("unknown volume driver")))
		Expect(volumeService.RequestedVolumes()).To(BeEmpty())
	})
})
