//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("listing vips", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		var err error

		env, err = integrationtest.NewEnvironment(database)
		Expect(err).NotTo(HaveOccurred())

		ctx = context.WithoutCancel(specCtx)

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})
	})

	addNetwork := func(name string, subnet string) uuid.UUID {
		network := models.NewNetwork(uuid.New(), name, models.NewVlanDetails(100), false, subnet, models.IpamModeAuto, models.DNSModeDefault, nil, nil)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Networks().Insert(network)
		})).To(Succeed())

		return network.GetID()
	}

	addExternalVip := func(name string, address string) {
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.IPAddresses().Insert(models.NewFloatingIPAddress(name, nil, address))
		})).To(Succeed())
	}

	list := func() []queries.Vip {
		result, err := queries.NewListVipsHandler(env.DBFactory).Handle(ctx, queries.ListVipsQuery{})
		Expect(err).NotTo(HaveOccurred())

		return result.Vips
	}

	It("lists nothing when there are no vips", func() {
		Expect(list()).To(BeEmpty())
	})

	It("lists the vips with their names and addresses", func() {
		addExternalVip("web", "203.0.113.10")
		addExternalVip("db", "203.0.113.11")

		vips := list()

		Expect(vips).To(HaveLen(2))

		addresses := map[string]string{}
		for _, vip := range vips {
			addresses[*vip.IPAddress.GetName()] = vip.IPAddress.GetAddress()
		}

		Expect(addresses).To(Equal(map[string]string{"web": "203.0.113.10", "db": "203.0.113.11"}))
	})

	It("lists a vip that no instance holds without a holder", func() {
		addExternalVip("web", "203.0.113.10")

		vips := list()

		Expect(vips).To(HaveLen(1))
		Expect(vips[0].HolderInstanceID).To(BeNil())
	})

	It("lists a vip that belongs to a network", func() {
		networkID := addNetwork("tenant", "10.0.0.0/24")

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.IPAddresses().Insert(models.NewFloatingIPAddress("web", &networkID, "10.0.0.5"))
		})).To(Succeed())

		vips := list()

		Expect(vips).To(HaveLen(1))
		Expect(vips[0].IPAddress.GetNetworkID()).To(Equal(&networkID))
	})

	It("does not list the fixed addresses of instances", func() {
		networkID := addNetwork("tenant", "10.0.0.0/24")

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.IPAddresses().Insert(models.NewIPAddress(networkID, "10.0.0.5"))
		})).To(Succeed())
		addExternalVip("web", "203.0.113.10")

		vips := list()

		Expect(vips).To(HaveLen(1))
		Expect(*vips[0].IPAddress.GetName()).To(Equal("web"))
	})
})
