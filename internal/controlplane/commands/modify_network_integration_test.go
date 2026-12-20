//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("modifying a network", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)
	})

	modify := func(command commands.ModifyNetworkCommand) error {
		_, err := commands.NewModifyNetworkHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, command)

		return err
	}

	inspect := func(identifier string) *models.Network {
		result, err := queries.NewInspectNetworkHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectNetworkQuery{Identifier: identifier})
		Expect(err).NotTo(HaveOccurred())

		return result.Network
	}

	Describe("renaming", func() {
		It("renames a network that has no instances, without reconciling it", func() {
			saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)

			Expect(modify(commands.ModifyNetworkCommand{Identifier: "tenant", Name: pointer.To("customers")})).To(Succeed())

			Expect(inspect("customers").GetName()).To(Equal("customers"))
			Expect(env.Reconciler.ReconciledNetworks()).To(BeEmpty())
		})

		It("finds the network by its id as well as by its name", func() {
			network := saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)

			Expect(modify(commands.ModifyNetworkCommand{Identifier: network.GetID().String(), Name: pointer.To("customers")})).To(Succeed())

			Expect(inspect("customers").GetID()).To(Equal(network.GetID()))
		})

		It("refuses a network that has instances", func() {
			network := saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)
			saveInstance(ctx, env, "web", saveNode(ctx, env, "10.255.0.1").GetID(), saveImageNamed(ctx, env, "debian"), models.InstanceStateRunning, models.NewVMDetails("", "", "", ""), network.GetID())

			err := modify(commands.ModifyNetworkCommand{Identifier: "tenant", Name: pointer.To("customers")})

			Expect(err).To(MatchError(models.ErrNetworkHasInstances))
			Expect(inspect("tenant").GetID()).To(Equal(network.GetID()))
		})

		It("accepts the name the network already has, even with instances", func() {
			network := saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)
			saveInstance(ctx, env, "web", saveNode(ctx, env, "10.255.0.1").GetID(), saveImageNamed(ctx, env, "debian"), models.InstanceStateRunning, models.NewVMDetails("", "", "", ""), network.GetID())

			Expect(modify(commands.ModifyNetworkCommand{Identifier: "tenant", Name: pointer.To("tenant")})).To(Succeed())
		})

		It("refuses a name that another network has", func() {
			saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)
			saveNetwork(ctx, env, "storage", 101, "10.2.0.0/24", models.IpamModeAuto)

			err := modify(commands.ModifyNetworkCommand{Identifier: "tenant", Name: pointer.To("storage")})

			Expect(err).To(MatchError(models.ErrNetworkNameTaken))
			Expect(inspect("tenant").GetName()).To(Equal("tenant"))
		})
	})

	Describe("changing the dns", func() {
		It("stores the new mode and nameservers, marks the network pending and reconciles it", func() {
			network := saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)

			err := modify(commands.ModifyNetworkCommand{
				Identifier: "tenant",
				DNS:        &commands.ModifyNetworkDNS{Mode: models.DNSModeCustom, Nameservers: []string{"1.1.1.1", "9.9.9.9"}},
			})

			Expect(err).NotTo(HaveOccurred())

			stored := inspect("tenant")
			Expect(stored.GetDNSMode()).To(Equal(models.DNSModeCustom))
			Expect(stored.GetDNSNameservers()).To(Equal([]string{"1.1.1.1", "9.9.9.9"}))
			Expect(stored.GetStatus()).To(Equal(models.NetworkStatusPending))
			Expect(env.Reconciler.ReconciledNetworks()).To(Equal([]uuid.UUID{network.GetID()}))
		})

		It("does not reconcile a network whose dns stays as it is", func() {
			saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)

			err := modify(commands.ModifyNetworkCommand{
				Identifier: "tenant",
				DNS:        &commands.ModifyNetworkDNS{Mode: models.DNSModeDefault},
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(inspect("tenant").GetStatus()).To(Equal(models.NetworkStatusReady))
			Expect(env.Reconciler.ReconciledNetworks()).To(BeEmpty())
		})

		It("refuses custom dns on a network without a subnet", func() {
			saveNetwork(ctx, env, "bare", 100, "", models.IpamModeManual)

			err := modify(commands.ModifyNetworkCommand{
				Identifier: "bare",
				DNS:        &commands.ModifyNetworkDNS{Mode: models.DNSModeCustom, Nameservers: []string{"1.1.1.1"}},
			})

			Expect(err).To(MatchError(models.ErrCustomDNSNeedsSubnet))
		})

		It("refuses any dns but the default on an unmanaged network", func() {
			saveNetwork(ctx, env, "raw", 100, "10.1.0.0/24", models.IpamModeUnmanaged)

			err := modify(commands.ModifyNetworkCommand{
				Identifier: "raw",
				DNS:        &commands.ModifyNetworkDNS{Mode: models.DNSModeCustom, Nameservers: []string{"1.1.1.1"}},
			})

			Expect(err).To(MatchError(models.ErrDNSModeNotDefaultOnUnmanaged))
			Expect(env.Reconciler.ReconciledNetworks()).To(BeEmpty())
		})
	})

	It("refuses a network that does not exist", func() {
		err := modify(commands.ModifyNetworkCommand{Identifier: "missing", Name: pointer.To("other")})

		Expect(err).To(MatchError(models.ErrNetworkNotFound))
	})
})
