//go:build integration

package commands_test

import (
	"beanstack/api/types"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/models"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("starting a microvm", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	blockVolume := func(serial string) *types.VmVolumeInfo {
		return &types.VmVolumeInfo{
			VolumeId: uuid.NewString(),
			PoolId:   uuid.NewString(),
			Driver:   &types.VmVolumeInfo_Local{Local: &types.LocalVolumeDriver{}},
			Content:  types.VolumeContent_VOLUME_CONTENT_BLOCK,
			Serial:   serial,
		}
	}

	start := func(command commands.StartMicroVMCommand) error {
		_, err := commands.NewStartMicroVMHandler(env.Endpoints()).Handle(ctx, command)

		return err
	}

	It("starts the microvm on the microvm manager", func() {
		id := uuid.NewString()

		Expect(start(commands.StartMicroVMCommand{ID: id})).To(Succeed())

		Expect(env.Managers.Calls()).To(Equal([]integrationtest.ManagerCall{{Manager: integrationtest.MicroVMManager, Operation: "StartVM", Subject: id}}))
	})

	It("attaches a block volume with its serial after the storage manager realized it", func() {
		volume := blockVolume("data-disk")
		id := uuid.NewString()

		Expect(start(commands.StartMicroVMCommand{ID: id, Volumes: []*types.VmVolumeInfo{volume}})).To(Succeed())

		Expect(env.Managers.CallsOf(integrationtest.StorageManager)).To(Equal([]integrationtest.ManagerCall{{Manager: integrationtest.StorageManager, Operation: "RealizeVolume", Subject: volume.GetVolumeId()}}))

		volumes := env.Managers.MicroVMVolumes()
		Expect(volumes).To(HaveLen(1))
		Expect(volumes[0].GetSerial()).To(Equal("data-disk"))
		Expect(volumes[0].GetPath()).To(Equal(integrationtest.RealizedVolume))
	})

	It("refuses a filesystem volume without starting the microvm", func() {
		volume := blockVolume("data-disk")
		volume.Content = types.VolumeContent_VOLUME_CONTENT_FILESYSTEM

		err := start(commands.StartMicroVMCommand{ID: uuid.NewString(), Volumes: []*types.VmVolumeInfo{volume}})

		Expect(err).To(HaveOccurred())
		Expect(env.Managers.CallsOf(integrationtest.MicroVMManager)).To(BeEmpty())
	})

	It("answers that the manager is unavailable when it is not running", func() {
		env.Managers.Stop()

		_, err := commands.NewStartMicroVMHandler(env.Endpoints()).Handle(ctx, commands.StartMicroVMCommand{ID: uuid.NewString()})

		Expect(err).To(MatchError(models.ErrManagerUnavailable))
	})
})
