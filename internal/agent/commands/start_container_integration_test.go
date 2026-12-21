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

var _ = Describe("starting a container", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	filesystemVolume := func(destination string) *types.VmVolumeInfo {
		return &types.VmVolumeInfo{
			VolumeId:    uuid.NewString(),
			PoolId:      uuid.NewString(),
			Driver:      &types.VmVolumeInfo_Local{Local: &types.LocalVolumeDriver{}},
			Content:     types.VolumeContent_VOLUME_CONTENT_FILESYSTEM,
			Destination: destination,
		}
	}

	start := func(command commands.StartContainerCommand) error {
		_, err := commands.NewStartContainerHandler(env.Endpoints()).Handle(ctx, command)

		return err
	}

	It("starts the container on the container manager", func() {
		id := uuid.NewString()

		Expect(start(commands.StartContainerCommand{ID: id})).To(Succeed())

		Expect(env.Managers.Calls()).To(Equal([]integrationtest.ManagerCall{{Manager: integrationtest.ContainerManager, Operation: "StartContainer", Subject: id}}))
	})

	It("mounts a filesystem volume at its destination after the storage manager realized it", func() {
		volume := filesystemVolume("/data")
		id := uuid.NewString()

		Expect(start(commands.StartContainerCommand{ID: id, Volumes: []*types.VmVolumeInfo{volume}})).To(Succeed())

		Expect(env.Managers.CallsOf(integrationtest.StorageManager)).To(Equal([]integrationtest.ManagerCall{{Manager: integrationtest.StorageManager, Operation: "RealizeVolume", Subject: volume.GetVolumeId()}}))

		mounts := env.Managers.ContainerMounts()
		Expect(mounts).To(HaveLen(1))
		Expect(mounts[0].GetSourcePath()).To(Equal(integrationtest.RealizedVolume))
		Expect(mounts[0].GetDestination()).To(Equal("/data"))
	})

	It("refuses a block volume without starting the container", func() {
		volume := filesystemVolume("/data")
		volume.Content = types.VolumeContent_VOLUME_CONTENT_BLOCK

		err := start(commands.StartContainerCommand{ID: uuid.NewString(), Volumes: []*types.VmVolumeInfo{volume}})

		Expect(err).To(HaveOccurred())
		Expect(env.Managers.CallsOf(integrationtest.ContainerManager)).To(BeEmpty())
	})

	It("refuses a volume without a destination without starting the container", func() {
		err := start(commands.StartContainerCommand{ID: uuid.NewString(), Volumes: []*types.VmVolumeInfo{filesystemVolume("")}})

		Expect(err).To(HaveOccurred())
		Expect(env.Managers.CallsOf(integrationtest.ContainerManager)).To(BeEmpty())
	})

	It("answers that the manager is unavailable when it is not running", func() {
		env.Managers.Stop()

		_, err := commands.NewStartContainerHandler(env.Endpoints()).Handle(ctx, commands.StartContainerCommand{ID: uuid.NewString()})

		Expect(err).To(MatchError(models.ErrManagerUnavailable))
	})
})
