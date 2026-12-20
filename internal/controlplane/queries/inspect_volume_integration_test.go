//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/utils/pointer"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("inspecting a volume", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})
	})

	inspect := func(identifier string) (queries.InspectVolumeResult, error) {
		return queries.NewInspectVolumeHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectVolumeQuery{Identifier: identifier})
	}

	It("returns the volume with its pool and without an instance when it is free", func() {
		pool := savePool(ctx, env, "fast")
		saveVolume(ctx, env, "data", pool.GetID())

		result, err := inspect("data")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Volume.Volume.GetName()).To(Equal("data"))
		Expect(result.Volume.Volume.GetSizeBytes()).To(Equal(uint64(10 << 30)))
		Expect(result.Volume.Pool.GetName()).To(Equal("fast"))
		Expect(result.Volume.AttachedInstanceName).To(BeNil())
	})

	It("names the instance the volume is attached to", func() {
		pool := savePool(ctx, env, "fast")
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := saveImage(ctx, env, "debian")
		instance := saveInstance(ctx, env, "web", node.GetID(), image.GetID())
		volume := saveVolume(ctx, env, "data", pool.GetID())

		volume.SetAttachedInstanceID(pointer.To(instance.Instance.GetID()))
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Volumes().Update(volume)
		})).To(Succeed())

		result, err := inspect("data")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Volume.AttachedInstanceName).To(HaveValue(Equal("web")))
	})

	It("finds the volume by its id as well as by its name", func() {
		pool := savePool(ctx, env, "fast")
		volume := saveVolume(ctx, env, "data", pool.GetID())

		result, err := inspect(volume.GetID().String())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Volume.Volume.GetName()).To(Equal("data"))
	})

	It("refuses a volume that does not exist", func() {
		_, err := inspect("missing")

		Expect(err).To(MatchError(models.ErrVolumeNotFound))
	})
})
