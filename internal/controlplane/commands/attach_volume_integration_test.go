//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("attaching a volume", func() {
	var (
		env     *integrationtest.Environment
		ctx     context.Context
		pool    *models.Pool
		nodeID  uuid.UUID
		imageID uuid.UUID
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		pool = savePool(ctx, env, "fast", models.NewLocalPoolDetails())
		nodeID = saveNode(ctx, env, "10.255.0.1").GetID()
		imageID = saveImageNamed(ctx, env, "debian")
	})

	attach := func(command commands.AttachVolumeCommand) error {
		_, err := commands.NewAttachVolumeHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, command)

		return err
	}

	stoppedVirtualMachine := func(name string) *models.Instance {
		return saveInstance(ctx, env, name, nodeID, imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))
	}

	stoppedContainer := func(name string) *models.Instance {
		return saveInstance(ctx, env, name, nodeID, imageID, models.InstanceStateStopped, models.NewContainerDetails(nil))
	}

	blockVolume := func(name string) *models.Volume {
		return saveVolume(ctx, env, name, pool.GetID(), &nodeID, models.VolumeContentBlock)
	}

	filesystemVolume := func(name string) *models.Volume {
		return saveVolume(ctx, env, name, pool.GetID(), &nodeID, models.VolumeContentFilesystem)
	}

	inspect := func(identifier string) *models.Volume {
		result, err := queries.NewInspectVolumeHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectVolumeQuery{Identifier: identifier})
		Expect(err).NotTo(HaveOccurred())

		return result.Volume.Volume
	}

	It("attaches a block volume to a stopped virtual machine", func() {
		instance := stoppedVirtualMachine("web")

		blockVolume("data")

		Expect(attach(commands.AttachVolumeCommand{Volume: "data", Instance: "web"})).To(Succeed())

		volume := inspect("data")
		Expect(volume.GetAttachedInstanceID()).To(HaveValue(Equal(instance.GetID())))
		Expect(volume.GetDestination()).To(BeNil())
	})

	It("finds the volume and the instance by their ids as well as by their names", func() {
		instance := stoppedVirtualMachine("web")
		volume := blockVolume("data")

		Expect(attach(commands.AttachVolumeCommand{Volume: volume.GetID().String(), Instance: instance.GetID().String()})).To(Succeed())

		Expect(inspect("data").GetAttachedInstanceID()).NotTo(BeNil())
	})

	It("attaches a filesystem volume to a stopped container at the destination it was given", func() {
		stoppedContainer("box")
		filesystemVolume("files")

		Expect(attach(commands.AttachVolumeCommand{Volume: "files", Instance: "box", Destination: "/data"})).To(Succeed())

		volume := inspect("files")
		Expect(volume.GetAttachedInstanceID()).NotTo(BeNil())
		Expect(volume.GetDestination()).To(HaveValue(Equal("/data")))
	})

	It("attaches a volume of a distributed pool to an instance on any node", func() {
		shared := savePool(ctx, env, "shared", models.NewCephPoolDetails("rbd", true))
		saveVolume(ctx, env, "data", shared.GetID(), nil, models.VolumeContentBlock)
		stoppedVirtualMachine("web")

		Expect(attach(commands.AttachVolumeCommand{Volume: "data", Instance: "web"})).To(Succeed())
	})

	It("refuses a volume that is not ready", func() {
		stoppedVirtualMachine("web")

		volume := blockVolume("data")

		volume.SetStatus(models.VolumeStatusPending)
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Volumes().Update(volume)
		})).To(Succeed())

		Expect(attach(commands.AttachVolumeCommand{Volume: "data", Instance: "web"})).To(MatchError(models.ErrVolumeNotReady))
	})

	It("refuses a volume that is attached already, and leaves it where it is", func() {
		first := stoppedVirtualMachine("first")
		stoppedVirtualMachine("second")
		blockVolume("data")

		Expect(attach(commands.AttachVolumeCommand{Volume: "data", Instance: "first"})).To(Succeed())

		Expect(attach(commands.AttachVolumeCommand{Volume: "data", Instance: "second"})).To(MatchError(models.ErrVolumeAlreadyAttached))

		Expect(inspect("data").GetAttachedInstanceID()).To(HaveValue(Equal(first.GetID())))
	})

	It("refuses an instance that is meant to be running", func() {
		saveInstance(ctx, env, "web", nodeID, imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))
		blockVolume("data")

		Expect(attach(commands.AttachVolumeCommand{Volume: "data", Instance: "web"})).To(MatchError(models.ErrVolumeAttachNeedsStoppedInstance))

		Expect(inspect("data").GetAttachedInstanceID()).To(BeNil())
	})

	It("refuses a block volume for a container", func() {
		stoppedContainer("box")
		blockVolume("data")

		Expect(attach(commands.AttachVolumeCommand{Volume: "data", Instance: "box"})).To(MatchError(models.ErrBlockVolumeOnContainer))
	})

	It("refuses a destination for a block volume", func() {
		stoppedVirtualMachine("web")
		blockVolume("data")

		Expect(attach(commands.AttachVolumeCommand{Volume: "data", Instance: "web", Destination: "/data"})).To(MatchError(models.ErrVolumeDestinationNotAllowed))
	})

	It("refuses a filesystem volume for a virtual machine", func() {
		stoppedVirtualMachine("web")
		filesystemVolume("files")

		Expect(attach(commands.AttachVolumeCommand{Volume: "files", Instance: "web", Destination: "/data"})).To(MatchError(models.ErrFilesystemVolumeOnVM))
	})

	It("refuses a filesystem volume for a container without a destination", func() {
		stoppedContainer("box")
		filesystemVolume("files")

		Expect(attach(commands.AttachVolumeCommand{Volume: "files", Instance: "box"})).To(MatchError(models.ErrVolumeDestinationRequired))
	})

	It("refuses a volume that lives on another node than the instance", func() {
		otherNodeID := saveNode(ctx, env, "10.255.0.2").GetID()

		stoppedVirtualMachine("web")
		saveVolume(ctx, env, "data", pool.GetID(), &otherNodeID, models.VolumeContentBlock)

		Expect(attach(commands.AttachVolumeCommand{Volume: "data", Instance: "web"})).To(MatchError(models.ErrVolumeOnDifferentNode))

		Expect(inspect("data").GetAttachedInstanceID()).To(BeNil())
	})

	It("refuses a volume that does not exist", func() {
		stoppedVirtualMachine("web")

		Expect(attach(commands.AttachVolumeCommand{Volume: "missing", Instance: "web"})).To(MatchError(models.ErrVolumeNotFound))
	})

	It("refuses an instance that does not exist", func() {
		blockVolume("data")

		Expect(attach(commands.AttachVolumeCommand{Volume: "data", Instance: "missing"})).To(MatchError(models.ErrInstanceNotFound))
	})
})
