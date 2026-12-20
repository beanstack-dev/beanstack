//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("inspecting a network", func() {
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

	inspect := func(identifier string) (queries.InspectNetworkResult, error) {
		return queries.NewInspectNetworkHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectNetworkQuery{Identifier: identifier})
	}

	It("returns the network with its subnet and modes", func() {
		saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")

		result, err := inspect("tenant")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Network.GetName()).To(Equal("tenant"))
		Expect(result.Network.GetSubnet()).To(Equal("10.0.0.0/24"))
		Expect(result.Network.GetIpamMode()).To(Equal(models.IpamModeAuto))
		Expect(result.Network.GetDNSMode()).To(Equal(models.DNSModeDefault))
	})

	It("finds the network by its id as well as by its name", func() {
		network := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")

		result, err := inspect(network.GetID().String())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Network.GetName()).To(Equal("tenant"))
	})

	It("returns the network that was asked for when there are several", func() {
		saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		saveNetwork(ctx, env, "storage", 101, "10.0.1.0/24")

		result, err := inspect("storage")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Network.GetSubnet()).To(Equal("10.0.1.0/24"))
	})

	It("refuses a network that does not exist", func() {
		saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")

		_, err := inspect("missing")

		Expect(err).To(MatchError(models.ErrNetworkNotFound))
	})
})
