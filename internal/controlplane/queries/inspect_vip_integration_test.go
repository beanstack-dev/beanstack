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

var _ = Describe("inspecting a vip", func() {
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

	addExternalVip := func(name string, address string) *models.IPAddress {
		vip := models.NewFloatingIPAddress(name, nil, address)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.IPAddresses().Insert(vip)
		})).To(Succeed())

		return vip
	}

	inspect := func(identifier string) (queries.InspectVipResult, error) {
		return queries.NewInspectVipHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectVipQuery{Identifier: identifier})
	}

	It("returns the vip without a holder when no instance wants it", func() {
		addExternalVip("web", "203.0.113.10")

		result, err := inspect("web")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Vip.IPAddress.GetAddress()).To(Equal("203.0.113.10"))
		Expect(result.Vip.HolderInstanceID).To(BeNil())
	})

	It("names the instance that is meant to hold the vip", func() {
		network := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := saveImage(ctx, env, "debian")
		instance := saveInstance(ctx, env, "web", node.GetID(), image.GetID(), network.GetID())
		adapterID := instance.Adapters[network.GetID()].GetID()

		networkID := network.GetID()
		vip := models.NewFloatingIPAddress("public", &networkID, "10.0.0.50")
		vip.SetDesiredNetworkAdapterID(&adapterID)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.IPAddresses().Insert(vip)
		})).To(Succeed())

		result, err := inspect("public")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Vip.HolderInstanceID).To(Equal(pointer.To(instance.Instance.GetID())))
	})

	It("finds the vip by its id as well as by its name", func() {
		vip := addExternalVip("web", "203.0.113.10")

		result, err := inspect(vip.GetID().String())

		Expect(err).NotTo(HaveOccurred())
		Expect(*result.Vip.IPAddress.GetName()).To(Equal("web"))
	})

	It("refuses a vip that does not exist", func() {
		_, err := inspect("missing")

		Expect(err).To(MatchError(models.ErrVipNotFound))
	})

	It("does not treat the fixed address of an instance as a vip", func() {
		network := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		address := models.NewIPAddress(network.GetID(), "10.0.0.5")

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.IPAddresses().Insert(address)
		})).To(Succeed())

		_, err := inspect(address.GetID().String())

		Expect(err).To(MatchError(models.ErrVipNotFound))
	})
})
