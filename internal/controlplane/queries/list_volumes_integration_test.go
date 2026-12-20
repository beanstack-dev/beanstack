//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/utils/pointer"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("listing volumes", func() {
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

	list := func() []queries.Volume {
		result, err := queries.NewListVolumesHandler(env.DBFactory).Handle(ctx, queries.ListVolumesQuery{})
		Expect(err).NotTo(HaveOccurred())

		return result.Volumes
	}

	It("lists nothing when there are no volumes", func() {
		Expect(list()).To(BeEmpty())
	})

	It("lists each volume with the pool it lives in", func() {
		fast := savePool(ctx, env, "fast")
		slow := savePool(ctx, env, "slow")
		saveVolume(ctx, env, "data", fast.GetID())
		saveVolume(ctx, env, "backup", slow.GetID())

		poolNames := map[string]string{}
		for _, volume := range list() {
			poolNames[volume.Volume.GetName()] = volume.Pool.GetName()
		}

		Expect(poolNames).To(Equal(map[string]string{"data": "fast", "backup": "slow"}))
	})

	It("names the instance a volume is attached to and leaves the others without one", func() {
		pool := savePool(ctx, env, "fast")
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := saveImage(ctx, env, "debian")
		instance := saveInstance(ctx, env, "web", node.GetID(), image.GetID())
		attached := saveVolume(ctx, env, "attached", pool.GetID())
		saveVolume(ctx, env, "free", pool.GetID())

		attached.SetAttachedInstanceID(pointer.To(instance.Instance.GetID()))
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Volumes().Update(attached)
		})).To(Succeed())

		instanceNames := map[string]*string{}
		for _, volume := range list() {
			instanceNames[volume.Volume.GetName()] = volume.AttachedInstanceName
		}

		Expect(instanceNames).To(HaveLen(2))
		Expect(instanceNames["attached"]).To(HaveValue(Equal("web")))
		Expect(instanceNames["free"]).To(BeNil())
	})
})
