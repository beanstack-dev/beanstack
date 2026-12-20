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

var _ = Describe("deleting a volume", func() {
	var (
		env  *integrationtest.Environment
		ctx  context.Context
		pool *models.Pool
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		pool = savePool(ctx, env, "fast", models.NewLocalPoolDetails())
	})

	deleteVolume := func(identifier string) error {
		_, err := commands.NewDeleteVolumeHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, commands.DeleteVolumeCommand{Identifier: identifier})

		return err
	}

	statusOf := func(identifier string) models.VolumeStatus {
		result, err := queries.NewInspectVolumeHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectVolumeQuery{Identifier: identifier})
		Expect(err).NotTo(HaveOccurred())

		return result.Volume.Volume.GetStatus()
	}

	It("keeps the volume, marks it as deleting and hands it to the reconciler", func() {
		volume := saveVolume(ctx, env, "data", pool.GetID(), nil, models.VolumeContentBlock)

		Expect(deleteVolume("data")).To(Succeed())

		Expect(statusOf("data")).To(Equal(models.VolumeStatusDeleting))
		Expect(env.Reconciler.ReconciledVolumes()).To(Equal([]uuid.UUID{volume.GetID()}))
	})

	It("finds the volume by its id as well as by its name", func() {
		volume := saveVolume(ctx, env, "data", pool.GetID(), nil, models.VolumeContentBlock)

		Expect(deleteVolume(volume.GetID().String())).To(Succeed())

		Expect(env.Reconciler.ReconciledVolumes()).To(Equal([]uuid.UUID{volume.GetID()}))
	})

	It("leaves the other volumes alone", func() {
		saveVolume(ctx, env, "data", pool.GetID(), nil, models.VolumeContentBlock)
		other := saveVolume(ctx, env, "backup", pool.GetID(), nil, models.VolumeContentBlock)

		Expect(deleteVolume("data")).To(Succeed())

		Expect(statusOf("backup")).To(Equal(models.VolumeStatusReady))
		Expect(env.Reconciler.ReconciledVolumes()).NotTo(ContainElement(other.GetID()))
	})

	It("refuses a volume that is attached to an instance", func() {
		volume := saveVolume(ctx, env, "data", pool.GetID(), nil, models.VolumeContentBlock)
		instance := saveInstance(ctx, env, "web", saveNode(ctx, env, "10.255.0.1").GetID(), saveImageNamed(ctx, env, "debian"), models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))

		volume.SetAttachedInstanceID(pointer.To(instance.GetID()))
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Volumes().Update(volume)
		})).To(Succeed())

		Expect(deleteVolume("data")).To(MatchError(models.ErrVolumeAttached))

		Expect(statusOf("data")).To(Equal(models.VolumeStatusReady))
		Expect(env.Reconciler.ReconciledVolumes()).To(BeEmpty())
	})

	It("refuses a volume that does not exist and reconciles nothing", func() {
		saveVolume(ctx, env, "data", pool.GetID(), nil, models.VolumeContentBlock)

		Expect(deleteVolume("missing")).To(MatchError(models.ErrVolumeNotFound))

		Expect(env.Reconciler.ReconciledVolumes()).To(BeEmpty())
	})
})
