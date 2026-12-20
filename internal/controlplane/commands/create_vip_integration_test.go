//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"
	"net/netip"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("creating a vip", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)
	})

	create := func(command commands.CreateVipCommand) (commands.CreateVipResult, error) {
		return commands.NewCreateVipHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, command)
	}

	inspect := func(identifier string) queries.Vip {
		result, err := queries.NewInspectVipHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectVipQuery{Identifier: identifier})
		Expect(err).NotTo(HaveOccurred())

		return result.Vip
	}

	Describe("without a network", func() {
		It("stores an external vip with the address it was given", func() {
			result, err := create(commands.CreateVipCommand{Name: "public", Address: "203.0.113.10"})

			Expect(err).NotTo(HaveOccurred())
			Expect(result.Address).To(Equal("203.0.113.10"))

			vip := inspect("public")
			Expect(vip.IPAddress.GetID()).To(Equal(result.ID))
			Expect(vip.IPAddress.GetAddress()).To(Equal("203.0.113.10"))
			Expect(vip.IPAddress.GetNetworkID()).To(BeNil())
			Expect(vip.IPAddress.GetKind()).To(Equal(models.IPAddressKindFloating))
		})

		It("refuses an address that another external vip already has", func() {
			_, err := create(commands.CreateVipCommand{Name: "public", Address: "203.0.113.10"})
			Expect(err).NotTo(HaveOccurred())

			_, err = create(commands.CreateVipCommand{Name: "other", Address: "203.0.113.10"})

			Expect(err).To(MatchError(models.ErrExternalVipAddressTaken))
		})
	})

	Describe("on a network", func() {
		var network *models.Network

		BeforeEach(func() {
			network = saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)
		})

		It("picks a free address from the subnet when none is given", func() {
			result, err := create(commands.CreateVipCommand{Name: "public", Network: "tenant"})

			Expect(err).NotTo(HaveOccurred())
			Expect(netip.MustParsePrefix("10.1.0.0/24").Contains(netip.MustParseAddr(result.Address))).To(BeTrue())

			vip := inspect("public")
			Expect(vip.IPAddress.GetNetworkID()).To(HaveValue(Equal(network.GetID())))
			Expect(vip.IPAddress.GetAddress()).To(Equal(result.Address))
		})

		It("picks a different address for each vip", func() {
			first, err := create(commands.CreateVipCommand{Name: "first", Network: "tenant"})
			Expect(err).NotTo(HaveOccurred())

			second, err := create(commands.CreateVipCommand{Name: "second", Network: "tenant"})
			Expect(err).NotTo(HaveOccurred())

			Expect(second.Address).NotTo(Equal(first.Address))
		})

		It("uses the address it was given", func() {
			result, err := create(commands.CreateVipCommand{Name: "public", Network: "tenant", Address: "10.1.0.100"})

			Expect(err).NotTo(HaveOccurred())
			Expect(result.Address).To(Equal("10.1.0.100"))
		})

		It("finds the network by its id as well as by its name", func() {
			_, err := create(commands.CreateVipCommand{Name: "public", Network: network.GetID().String(), Address: "10.1.0.100"})

			Expect(err).NotTo(HaveOccurred())
		})

		It("refuses an address that another vip already has", func() {
			_, err := create(commands.CreateVipCommand{Name: "first", Network: "tenant", Address: "10.1.0.100"})
			Expect(err).NotTo(HaveOccurred())

			_, err = create(commands.CreateVipCommand{Name: "second", Network: "tenant", Address: "10.1.0.100"})

			Expect(err).To(MatchError(models.ErrAddressIsVip))
		})

		It("refuses an address outside the subnet", func() {
			_, err := create(commands.CreateVipCommand{Name: "public", Network: "tenant", Address: "192.168.0.5"})

			Expect(err).To(MatchError(models.ErrAddressOutsideSubnet))
		})

		It("refuses the gateway, the network address and the broadcast address", func() {
			_, err := create(commands.CreateVipCommand{Name: "gateway", Network: "tenant", Address: "10.1.0.1"})
			Expect(err).To(MatchError(models.ErrAddressIsGateway))

			_, err = create(commands.CreateVipCommand{Name: "network", Network: "tenant", Address: "10.1.0.0"})
			Expect(err).To(MatchError(models.ErrAddressIsNetworkAddress))

			_, err = create(commands.CreateVipCommand{Name: "broadcast", Network: "tenant", Address: "10.1.0.255"})
			Expect(err).To(MatchError(models.ErrAddressIsBroadcast))
		})

		It("refuses a name that is taken", func() {
			_, err := create(commands.CreateVipCommand{Name: "public", Network: "tenant"})
			Expect(err).NotTo(HaveOccurred())

			_, err = create(commands.CreateVipCommand{Name: "public", Network: "tenant"})

			Expect(err).To(MatchError(models.ErrVipNameTaken))
		})

		It("refuses a network that does not exist", func() {
			_, err := create(commands.CreateVipCommand{Name: "public", Network: "missing"})

			Expect(err).To(MatchError(models.ErrNetworkNotFound))
		})
	})

	It("refuses a network without an address when the network needs one to be supplied", func() {
		saveNetwork(ctx, env, "manual", 100, "10.1.0.0/24", models.IpamModeManual)

		_, err := create(commands.CreateVipCommand{Name: "public", Network: "manual"})

		Expect(err).To(MatchError(models.ErrManualAddressMissing))
	})

	It("refuses a network that has no addresses managed by beanstack", func() {
		saveNetwork(ctx, env, "unmanaged", 100, "10.1.0.0/24", models.IpamModeUnmanaged)

		_, err := create(commands.CreateVipCommand{Name: "public", Network: "unmanaged"})

		Expect(err).To(MatchError(models.ErrVipOnUnmanagedNetwork))
	})

	It("refuses a network without a subnet to pick an address from", func() {
		saveNetwork(ctx, env, "bare", 100, "", models.IpamModeAuto)

		_, err := create(commands.CreateVipCommand{Name: "public", Network: "bare"})

		Expect(err).To(MatchError(models.ErrNoSubnetToAllocateFrom))
	})
})
