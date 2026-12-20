//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"
	"fmt"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("creating a network", func() {
	var (
		env       *integrationtest.Environment
		ctx       context.Context
		nodeCount int
	)

	BeforeEach(func(specCtx SpecContext) {
		var err error

		env, err = integrationtest.NewEnvironment(database)
		Expect(err).NotTo(HaveOccurred())

		ctx = context.WithoutCancel(specCtx)
		nodeCount = 0

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})
	})

	addNode := func() uuid.UUID {
		nodeCount++

		node := models.NewNode(
			uuid.NewString(),
			[]byte(uuid.NewString()),
			fmt.Sprintf("10.255.0.%d", nodeCount),
			4547,
			4548,
			"default",
			"x86_64",
			4,
			8<<30,
			100<<30,
		)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Nodes().Insert(node)
		})).To(Succeed())

		return node.GetID()
	}

	vlanNetwork := func(name string, vlanID uint32) commands.CreateNetworkCommand {
		return commands.CreateNetworkCommand{
			ID:        uuid.New(),
			Name:      name,
			Transport: commands.VlanTransport{VlanID: vlanID},
			Subnet:    "10.0.0.0/24",
			IpamMode:  models.IpamModeAuto,
			DNSMode:   models.DNSModeDefault,
		}
	}

	create := func(command commands.CreateNetworkCommand) error {
		_, err := commands.NewCreateNetworkHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, command)

		return err
	}

	inspect := func(name string) *models.Network {
		result, err := queries.NewInspectNetworkHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectNetworkQuery{Identifier: name})
		Expect(err).NotTo(HaveOccurred())

		return result.Network
	}

	listNetworks := func() []*models.Network {
		result, err := queries.NewListNetworksHandler(env.DBFactory).Handle(ctx, queries.ListNetworksQuery{})
		Expect(err).NotTo(HaveOccurred())

		return result.Networks
	}

	Describe("a vlan network", func() {
		It("stores the name, the subnet and the modes it was created with", func() {
			command := vlanNetwork("backend", 100)
			command.IpamMode = models.IpamModeManual
			command.DNSMode = models.DNSModeCustom
			command.DNSNameservers = []string{"10.0.0.53"}

			Expect(create(command)).To(Succeed())

			network := inspect("backend")
			Expect(network.GetID()).To(Equal(command.ID))
			Expect(network.GetSubnet()).To(Equal("10.0.0.0/24"))
			Expect(network.GetIpamMode()).To(Equal(models.IpamModeManual))
			Expect(network.GetDNSMode()).To(Equal(models.DNSModeCustom))
			Expect(network.GetDNSNameservers()).To(Equal([]string{"10.0.0.53"}))
		})

		It("is found by its id as well as by its name", func() {
			command := vlanNetwork("backend", 100)

			Expect(create(command)).To(Succeed())

			Expect(inspect(command.ID.String()).GetName()).To(Equal("backend"))
		})

		It("refuses a second network with the same name and keeps the first", func() {
			first := vlanNetwork("backend", 100)
			Expect(create(first)).To(Succeed())

			err := create(vlanNetwork("backend", 101))

			Expect(err).To(MatchError(models.ErrNetworkNameTaken))
			Expect(listNetworks()).To(HaveLen(1))
			Expect(inspect("backend").GetID()).To(Equal(first.ID))
		})

		It("refuses a second network with the same id", func() {
			first := vlanNetwork("backend", 100)
			Expect(create(first)).To(Succeed())

			second := vlanNetwork("frontend", 101)
			second.ID = first.ID

			Expect(create(second)).To(MatchError(models.ErrNetworkIDTaken))
			Expect(listNetworks()).To(HaveLen(1))
		})

		It("refuses a node, because only local networks have one", func() {
			nodeID := addNode()
			command := vlanNetwork("backend", 100)
			command.Node = nodeID.String()

			Expect(create(command)).To(MatchError(models.ErrNetworkNodeOnlyForLocalTransport))
			Expect(listNetworks()).To(BeEmpty())
		})
	})

	Describe("a local network", func() {
		localNetwork := func(name string, node string) commands.CreateNetworkCommand {
			return commands.CreateNetworkCommand{
				ID:        uuid.New(),
				Name:      name,
				Transport: commands.LocalTransport{},
				IpamMode:  models.IpamModeManual,
				DNSMode:   models.DNSModeDefault,
				Node:      node,
			}
		}

		It("is placed on the only node when none is named", func() {
			nodeID := addNode()

			Expect(create(localNetwork("scratch", ""))).To(Succeed())

			Expect(inspect("scratch").GetNodeID()).To(Equal(&nodeID))
		})

		It("is placed on the node it names", func() {
			addNode()
			second := addNode()

			Expect(create(localNetwork("scratch", second.String()))).To(Succeed())

			Expect(inspect("scratch").GetNodeID()).To(Equal(&second))
		})

		It("refuses to guess when the cluster has several nodes and none is named", func() {
			addNode()
			addNode()

			Expect(create(localNetwork("scratch", ""))).To(MatchError(models.ErrLocalNetworkNeedsNode))
			Expect(listNetworks()).To(BeEmpty())
		})

		It("refuses when the cluster has no node", func() {
			Expect(create(localNetwork("scratch", ""))).To(MatchError(models.ErrNoNodeForLocalNetwork))
			Expect(listNetworks()).To(BeEmpty())
		})

		It("refuses a node that does not exist", func() {
			addNode()

			err := create(localNetwork("scratch", uuid.NewString()))

			Expect(err).To(HaveOccurred())
			Expect(listNetworks()).To(BeEmpty())
		})
	})

	Describe("vxlan networks", func() {
		vxlanNetwork := func(name string) commands.CreateNetworkCommand {
			return commands.CreateNetworkCommand{
				ID:        uuid.New(),
				Name:      name,
				Transport: commands.VxlanVtepTransport{},
				IpamMode:  models.IpamModeManual,
				DNSMode:   models.DNSModeDefault,
			}
		}

		vniOf := func(network *models.Network) uint32 {
			details, ok := network.GetDetails().(*models.VxlanVtepDetails)
			Expect(ok).To(BeTrue())

			return details.Vni
		}

		It("gets a vni each", func() {
			Expect(create(vxlanNetwork("one"))).To(Succeed())
			Expect(create(vxlanNetwork("two"))).To(Succeed())

			Expect(vniOf(inspect("one"))).NotTo(Equal(vniOf(inspect("two"))))
		})
	})
})
