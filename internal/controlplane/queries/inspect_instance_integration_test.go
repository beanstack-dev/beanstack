//go:build integration

package queries_test

import (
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

var _ = Describe("inspecting an instance", func() {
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

	inspect := func(identifier string) (queries.InspectInstanceResult, error) {
		return queries.NewInspectInstanceHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectInstanceQuery{Identifier: identifier})
	}

	It("returns the instance with the name of its image and without a kernel", func() {
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := saveImage(ctx, env, "debian")
		saveInstance(ctx, env, "web", node.GetID(), image.GetID())

		result, err := inspect("web")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Instance.GetName()).To(Equal("web"))
		Expect(result.Image).To(Equal("debian"))
		Expect(result.Kernel).To(BeEmpty())
		Expect(result.Networks).To(BeEmpty())
	})

	It("falls back to the checksum of an image that has no name", func() {
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := models.NewImage(uuid.New(), "abc123", models.ImageTypeVMImage, "x86_64", nil, nil, nil, models.InitModeImage, 1024)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Images().Insert(image)
		})).To(Succeed())
		saveInstance(ctx, env, "web", node.GetID(), image.GetID())

		result, err := inspect("web")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Image).To(Equal("abc123"))
	})

	It("lists each network with its adapter and addresses, in the order the instance was created with", func() {
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := saveImage(ctx, env, "debian")
		tenant := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		storage := saveNetwork(ctx, env, "storage", 101, "10.0.1.0/24")
		saved := saveInstance(ctx, env, "web", node.GetID(), image.GetID(), storage.GetID(), tenant.GetID())
		saveAddress(ctx, env, tenant.GetID(), saved.Adapters[tenant.GetID()].GetID(), "10.0.0.5")
		saveAddress(ctx, env, storage.GetID(), saved.Adapters[storage.GetID()].GetID(), "10.0.1.7")

		result, err := inspect("web")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Networks).To(HaveLen(2))
		Expect(result.Networks[0].Network.GetName()).To(Equal("storage"))
		Expect(result.Networks[0].Addresses).To(Equal([]string{"10.0.1.7"}))
		Expect(result.Networks[0].Adapter.GetID()).To(Equal(saved.Adapters[storage.GetID()].GetID()))
		Expect(result.Networks[1].Network.GetName()).To(Equal("tenant"))
		Expect(result.Networks[1].Addresses).To(Equal([]string{"10.0.0.5"}))
	})

	It("lists the volumes attached to the instance and no others", func() {
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := saveImage(ctx, env, "debian")
		saved := saveInstance(ctx, env, "web", node.GetID(), image.GetID())
		pool := savePool(ctx, env, "fast")
		attached := saveVolume(ctx, env, "data", pool.GetID())
		saveVolume(ctx, env, "spare", pool.GetID())
		attached.SetAttachedInstanceID(pointer.To(saved.Instance.GetID()))

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Volumes().Update(attached)
		})).To(Succeed())

		result, err := inspect("web")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Volumes).To(HaveLen(1))
		Expect(result.Volumes[0].GetID()).To(Equal(attached.GetID()))
	})

	It("names the kernel image of a micro vm", func() {
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := saveImage(ctx, env, "rootfs")
		kernel := saveImage(ctx, env, "kernel")
		microVM := models.NewInstance(
			uuid.New(), "micro", models.InstanceStateRunning, node.GetID(), image.GetID(), "default", "x86_64", "",
			1, 1<<30, 10<<30, false, nil, models.NewMicroVMDetails(kernel.GetID(), "", "", "", ""), uuid.NewString(),
		)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Instances().Insert(microVM)
		})).To(Succeed())

		result, err := inspect("micro")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Image).To(Equal("rootfs"))
		Expect(result.Kernel).To(Equal("kernel"))
	})

	It("finds the instance by its id as well as by its name", func() {
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := saveImage(ctx, env, "debian")
		saved := saveInstance(ctx, env, "web", node.GetID(), image.GetID())

		result, err := inspect(saved.Instance.GetID().String())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Instance.GetName()).To(Equal("web"))
	})

	It("refuses an instance that does not exist", func() {
		_, err := inspect("missing")

		Expect(err).To(MatchError(models.ErrInstanceNotFound))
	})
})
