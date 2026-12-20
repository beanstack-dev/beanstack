//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("detaching a volume", func() {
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

	detach := func(identifier string) error {
		_, err := commands.NewDetachVolumeHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, commands.DetachVolumeCommand{Volume: identifier})

		return err
	}

	attachedVolume := func(name string, instance *models.Instance, destination *string) *models.Volume {
		volume := saveVolume(ctx, env, name, pool.GetID(), &nodeID, models.VolumeContentBlock)

		volume.SetAttachedInstanceID(pointer.To(instance.GetID()))
		volume.SetDestination(destination)
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Volumes().Update(volume)
		})).To(Succeed())

		return volume
	}

	inspect := func(identifier string) *models.Volume {
		result, err := queries.NewInspectVolumeHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectVolumeQuery{Identifier: identifier})
		Expect(err).NotTo(HaveOccurred())

		return result.Volume.Volume
	}

	It("detaches a volume from a stopped instance and forgets its destination", func() {
		instance := saveInstance(ctx, env, "box", nodeID, imageID, models.InstanceStateStopped, models.NewContainerDetails(nil))
		attachedVolume("data", instance, pointer.To("/data"))

		Expect(detach("data")).To(Succeed())

		volume := inspect("data")
		Expect(volume.GetAttachedInstanceID()).To(BeNil())
		Expect(volume.GetDestination()).To(BeNil())
	})

	It("finds the volume by its id as well as by its name", func() {
		instance := saveInstance(ctx, env, "web", nodeID, imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))
		volume := attachedVolume("data", instance, nil)

		Expect(detach(volume.GetID().String())).To(Succeed())

		Expect(inspect("data").GetAttachedInstanceID()).To(BeNil())
	})

	It("accepts a volume that is not attached", func() {
		saveVolume(ctx, env, "data", pool.GetID(), &nodeID, models.VolumeContentBlock)

		Expect(detach("data")).To(Succeed())
	})

	It("leaves the volumes of other instances attached", func() {
		first := saveInstance(ctx, env, "first", nodeID, imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))
		second := saveInstance(ctx, env, "second", nodeID, imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))

		attachedVolume("first-data", first, nil)
		attachedVolume("second-data", second, nil)

		Expect(detach("first-data")).To(Succeed())

		Expect(inspect("second-data").GetAttachedInstanceID()).To(HaveValue(Equal(second.GetID())))
	})

	It("refuses a volume of an instance that is meant to be running, and keeps it attached", func() {
		instance := saveInstance(ctx, env, "web", nodeID, imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))
		attachedVolume("data", instance, nil)

		Expect(detach("data")).To(MatchError(models.ErrVolumeDetachNeedsStoppedInstance))

		Expect(inspect("data").GetAttachedInstanceID()).To(HaveValue(Equal(instance.GetID())))
	})

	It("refuses a volume that does not exist", func() {
		Expect(detach("missing")).To(MatchError(models.ErrVolumeNotFound))
	})
})
