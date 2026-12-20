//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	gib          = uint64(1) << 30
	baselineRAM  = gib
	baselineDisk = 10 * gib
)

type nodeSpec struct {
	arch     string
	nodePool string
	cpu      uint32
	ram      uint64
	disk     uint64
}

var _ = Describe("creating an instance", func() {
	var (
		env       *integrationtest.Environment
		ctx       context.Context
		imageName string
		nodeCount int
		vlanID    uint32
	)

	BeforeEach(func(specCtx SpecContext) {
		var err error

		env, err = integrationtest.NewEnvironment(database)
		Expect(err).NotTo(HaveOccurred())

		ctx = context.WithoutCancel(specCtx)
		nodeCount = 0
		vlanID = 100

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})

		imageName = createImage(ctx, env, "debian")
	})

	addNode := func(spec nodeSpec) uuid.UUID {
		nodeCount++

		if spec.arch == "" {
			spec.arch = "x86_64"
		}

		if spec.nodePool == "" {
			spec.nodePool = "default"
		}

		node := models.NewNode(
			uuid.NewString(),
			[]byte(uuid.NewString()),
			fmt.Sprintf("10.255.0.%d", nodeCount),
			4547,
			4548,
			spec.nodePool,
			spec.arch,
			spec.cpu,
			spec.ram,
			spec.disk,
		)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Nodes().Insert(node)
		})).To(Succeed())

		return node.GetID()
	}

	defaultNode := func() uuid.UUID {
		return addNode(nodeSpec{cpu: 4, ram: 8 * gib, disk: 100 * gib})
	}

	submitNetwork := func(command commands.CreateNetworkCommand) uuid.UUID {
		command.ID = uuid.New()
		command.DNSMode = models.DNSModeDefault

		_, err := commands.NewCreateNetworkHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, command)
		Expect(err).NotTo(HaveOccurred())

		return command.ID
	}

	createNetwork := func(name string, subnet string, ipamMode models.IpamMode) string {
		vlanID++
		submitNetwork(commands.CreateNetworkCommand{
			Name:      name,
			Transport: commands.VlanTransport{VlanID: vlanID},
			Subnet:    subnet,
			IpamMode:  ipamMode,
		})

		return name
	}

	createLocalNetwork := func(name string, nodeID uuid.UUID) string {
		submitNetwork(commands.CreateNetworkCommand{
			Name:      name,
			Transport: commands.LocalTransport{},
			IpamMode:  models.IpamModeManual,
			Node:      nodeID.String(),
		})

		return name
	}

	validInstance := func(name string) commands.CreateInstanceCommand {
		return commands.CreateInstanceCommand{
			ID:           uuid.New(),
			Name:         name,
			Image:        imageName,
			Arch:         "x86_64",
			CPUCount:     1,
			RAMBytes:     baselineRAM,
			DiskBytes:    baselineDisk,
			DesiredState: models.InstanceStateRunning,
			Details:      commands.VMDetails{},
		}
	}

	create := func(command commands.CreateInstanceCommand) error {
		_, err := commands.NewCreateInstanceHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, command)

		return err
	}

	inspect := func(name string) queries.InspectInstanceResult {
		result, err := queries.NewInspectInstanceHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectInstanceQuery{Identifier: name})
		Expect(err).NotTo(HaveOccurred())

		return result
	}

	expectNoInstance := func(name string) {
		_, err := queries.NewInspectInstanceHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectInstanceQuery{Identifier: name})
		Expect(err).To(MatchError(models.ErrInstanceNotFound))
	}

	expectReserved := func(nodeID uuid.UUID, cpu uint32, ram uint64, disk uint64) {
		node, err := env.Node(ctx, nodeID)
		Expect(err).NotTo(HaveOccurred())
		Expect(node.GetCPUCountReserved()).To(Equal(cpu))
		Expect(node.GetRAMBytesReserved()).To(Equal(ram))
		Expect(node.GetDiskBytesReserved()).To(Equal(disk))
	}

	addressesOf := func(name string) []string {
		var addresses []string

		for _, network := range inspect(name).Networks {
			addresses = append(addresses, network.Addresses...)
		}

		return addresses
	}

	Describe("placement", func() {
		It("places it on a node with room, reserves its resources there and hands it to the reconciler", func() {
			nodeID := defaultNode()
			command := validInstance("web")
			command.CPUCount = 2

			Expect(create(command)).To(Succeed())

			result := inspect("web")
			Expect(result.Instance.GetID()).To(Equal(command.ID))
			Expect(result.Instance.GetNodeID()).To(Equal(nodeID))
			Expect(result.Instance.GetReservationStatus()).To(Equal(models.ReservationStatusConfirmed))
			Expect(result.Instance.GetDesiredState()).To(Equal(models.InstanceStateRunning))
			expectReserved(nodeID, 2, baselineRAM, baselineDisk)
			Expect(env.Reconciler.CreatedInstances()).To(Equal([]uuid.UUID{command.ID}))
		})

		It("refuses with insufficient capacity when no node has room, and records nothing", func() {
			nodeID := defaultNode()
			command := validInstance("big")
			command.CPUCount = 8

			Expect(create(command)).To(MatchError(models.ErrInsufficientCapacity))

			expectNoInstance("big")
			expectReserved(nodeID, 0, 0, 0)
			Expect(env.Reconciler.CreatedInstances()).To(BeEmpty())
		})

		It("refuses with insufficient capacity when there is no node at all", func() {
			Expect(create(validInstance("web"))).To(MatchError(models.ErrInsufficientCapacity))
		})

		It("counts what earlier instances reserved, filling a node exactly", func() {
			nodeID := defaultNode()
			one := validInstance("one")
			one.CPUCount = 2
			two := validInstance("two")
			two.CPUCount = 2
			three := validInstance("three")
			three.CPUCount = 1

			Expect(create(one)).To(Succeed())
			Expect(create(two)).To(Succeed())
			Expect(create(three)).To(MatchError(models.ErrInsufficientCapacity))

			expectReserved(nodeID, 4, 2*baselineRAM, 2*baselineDisk)
		})

		It("refuses when memory runs out even though cpus are free", func() {
			addNode(nodeSpec{cpu: 16, ram: baselineRAM + baselineRAM/2, disk: 100 * gib})

			Expect(create(validInstance("one"))).To(Succeed())
			Expect(create(validInstance("two"))).To(MatchError(models.ErrInsufficientCapacity))
		})

		It("places only on nodes of the requested architecture", func() {
			addNode(nodeSpec{arch: "aarch64", nodePool: "default", cpu: 64, ram: 64 * gib, disk: gib * 1000})

			command := validInstance("web")
			command.Arch = "x86_64"

			Expect(create(command)).To(MatchError(models.ErrInsufficientCapacity))
		})

		It("places only in the requested node pool", func() {
			defaultNode()

			gpuNodeID := addNode(nodeSpec{nodePool: "gpu", cpu: 4, ram: 8 * gib, disk: 100 * gib})

			command := validInstance("trainer")
			command.NodePool = "gpu"

			Expect(create(command)).To(Succeed())
			Expect(inspect("trainer").Instance.GetNodeID()).To(Equal(gpuNodeID))
		})

		It("refuses a node pool no node belongs to", func() {
			defaultNode()

			command := validInstance("trainer")
			command.NodePool = "gpu"

			Expect(create(command)).To(MatchError(models.ErrInsufficientCapacity))
		})

		It("refuses a second instance with the same name and keeps the first one's reservation only", func() {
			nodeID := defaultNode()
			firstCommand := validInstance("web")
			secondCommand := validInstance("web")

			Expect(create(firstCommand)).To(Succeed())
			Expect(create(secondCommand)).To(MatchError(models.ErrInstanceNameTaken))

			Expect(inspect("web").Instance.GetID()).To(Equal(firstCommand.ID))
			expectReserved(nodeID, 1, baselineRAM, baselineDisk)
		})

		It("refuses an unknown image and reserves nothing", func() {
			nodeID := defaultNode()
			command := validInstance("web")
			command.Image = "no-such-image"

			Expect(create(command)).To(MatchError(models.ErrImageNotFound))

			expectNoInstance("web")
			expectReserved(nodeID, 0, 0, 0)
		})

		It("refuses an unknown network and reserves nothing", func() {
			nodeID := defaultNode()
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: "no-such-network", MacAddress: randomMac()},
			}

			Expect(create(command)).To(MatchError(models.ErrNetworkNotFound))

			expectNoInstance("web")
			expectReserved(nodeID, 0, 0, 0)
		})
	})

	Describe("node pins from local networks", func() {
		It("places it on the local network's node even when another node fits it more tightly", func() {
			addNode(nodeSpec{cpu: 2, ram: 2 * gib, disk: 20 * gib})
			roomyNodeID := addNode(nodeSpec{cpu: 64, ram: 256 * gib, disk: 1000 * gib})

			localNetworkName := createLocalNetwork("local", roomyNodeID)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: localNetworkName, MacAddress: randomMac(), Addresses: []string{"192.0.2.10"}},
			}

			Expect(create(command)).To(Succeed())

			Expect(inspect("web").Instance.GetNodeID()).To(Equal(roomyNodeID))
		})

		It("places it on the local network's node when a network without a node comes first", func() {
			addNode(nodeSpec{cpu: 2, ram: 2 * gib, disk: 20 * gib})
			roomyNodeID := addNode(nodeSpec{cpu: 64, ram: 256 * gib, disk: 1000 * gib})

			tenantNetworkName := createNetwork("tenant", "10.1.0.0/24", models.IpamModeAuto)
			localNetworkName := createLocalNetwork("local", roomyNodeID)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: tenantNetworkName, MacAddress: randomMac()},
				{Identifier: localNetworkName, MacAddress: randomMac(), Addresses: []string{"192.0.2.10"}},
			}

			Expect(create(command)).To(Succeed())

			Expect(inspect("web").Instance.GetNodeID()).To(Equal(roomyNodeID))
		})

		It("refuses networks pinned to different nodes", func() {
			firstNodeID := defaultNode()
			secondNodeID := defaultNode()
			firstNetworkName := createLocalNetwork("a", firstNodeID)
			secondNetworkName := createLocalNetwork("b", secondNodeID)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: firstNetworkName, MacAddress: randomMac(), Addresses: []string{"192.0.2.10"}},
				{Identifier: secondNetworkName, MacAddress: randomMac(), Addresses: []string{"192.0.2.11"}},
			}

			err := create(command)

			Expect(err).To(MatchError(models.ErrConflictingNodePins))
			expectNoInstance("web")
		})

		It("accepts two local networks pinned to the same node", func() {
			nodeID := defaultNode()
			firstNetworkName := createLocalNetwork("a", nodeID)
			secondNetworkName := createLocalNetwork("b", nodeID)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: firstNetworkName, MacAddress: randomMac(), Addresses: []string{"192.0.2.10"}},
				{Identifier: secondNetworkName, MacAddress: randomMac(), Addresses: []string{"192.0.2.11"}},
			}

			Expect(create(command)).To(Succeed())
			Expect(inspect("web").Instance.GetNodeID()).To(Equal(nodeID))
		})

		It("refuses with insufficient capacity when the pinned node is full instead of placing it elsewhere", func() {
			smallNodeID := addNode(nodeSpec{cpu: 1, ram: 8 * gib, disk: 100 * gib})
			roomyNodeID := defaultNode()

			localNetworkName := createLocalNetwork("local", smallNodeID)
			command := validInstance("web")
			command.CPUCount = 2
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: localNetworkName, MacAddress: randomMac(), Addresses: []string{"192.0.2.10"}},
			}

			Expect(create(command)).To(MatchError(models.ErrInsufficientCapacity))

			expectReserved(smallNodeID, 0, 0, 0)
			expectReserved(roomyNodeID, 0, 0, 0)
		})
	})

	Describe("networks and addresses", func() {
		var nodeID uuid.UUID

		BeforeEach(func() {
			nodeID = defaultNode()
		})

		It("gives auto-addressed instances the lowest free addresses after the gateway", func() {
			networkName := createNetwork("tenant", "10.1.0.0/24", models.IpamModeAuto)
			one := validInstance("one")
			one.Networks = []commands.CreateInstanceNetwork{{Identifier: networkName, MacAddress: randomMac()}}
			two := validInstance("two")
			two.Networks = []commands.CreateInstanceNetwork{{Identifier: networkName, MacAddress: randomMac()}}

			Expect(create(one)).To(Succeed())
			Expect(create(two)).To(Succeed())

			Expect(addressesOf("one")).To(Equal([]string{"10.1.0.2"}))
			Expect(addressesOf("two")).To(Equal([]string{"10.1.0.3"}))
		})

		It("refuses once the subnet is exhausted, never handing out the broadcast address", func() {
			networkName := createNetwork("tiny", "10.2.0.0/30", models.IpamModeAuto)
			one := validInstance("one")
			one.Networks = []commands.CreateInstanceNetwork{{Identifier: networkName, MacAddress: randomMac()}}
			two := validInstance("two")
			two.Networks = []commands.CreateInstanceNetwork{{Identifier: networkName, MacAddress: randomMac()}}

			Expect(create(one)).To(Succeed())
			Expect(create(two)).To(MatchError(models.ErrSubnetExhausted))

			Expect(addressesOf("one")).To(Equal([]string{"10.2.0.2"}))
			expectNoInstance("two")
		})

		It("gives a manually addressed instance exactly the addresses it asked for", func() {
			networkName := createNetwork("tenant", "10.1.0.0/24", models.IpamModeManual)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: networkName, MacAddress: randomMac(), Addresses: []string{"10.1.0.50", "10.1.0.51"}},
			}

			Expect(create(command)).To(Succeed())

			Expect(addressesOf("web")).To(ConsistOf("10.1.0.50", "10.1.0.51"))
		})

		It("gives an instance on a manual network that asked for no address none at all", func() {
			networkName := createNetwork("tenant", "10.1.0.0/24", models.IpamModeManual)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{{Identifier: networkName, MacAddress: randomMac()}}

			Expect(create(command)).To(Succeed())

			Expect(addressesOf("web")).To(BeEmpty())
		})

		DescribeTable("refuses a requested address beanstack must not hand out",
			func(address string, expected error) {
				networkName := createNetwork("tenant", "10.1.0.0/24", models.IpamModeManual)
				command := validInstance("web")
				command.Networks = []commands.CreateInstanceNetwork{
					{Identifier: networkName, MacAddress: randomMac(), Addresses: []string{address}},
				}

				Expect(create(command)).To(MatchError(expected))

				expectNoInstance("web")
			},
			Entry("not an address", "ten.one", models.ErrAddressInvalid),
			Entry("outside the subnet", "10.9.0.5", models.ErrAddressOutsideSubnet),
			Entry("the network address", "10.1.0.0", models.ErrAddressIsNetworkAddress),
			Entry("the gateway", "10.1.0.1", models.ErrAddressIsGateway),
			Entry("the broadcast address", "10.1.0.255", models.ErrAddressIsBroadcast),
		)

		It("refuses an address another instance holds", func() {
			networkName := createNetwork("tenant", "10.1.0.0/24", models.IpamModeManual)
			one := validInstance("one")
			one.Networks = []commands.CreateInstanceNetwork{
				{Identifier: networkName, MacAddress: randomMac(), Addresses: []string{"10.1.0.50"}},
			}
			two := validInstance("two")
			two.Networks = []commands.CreateInstanceNetwork{
				{Identifier: networkName, MacAddress: randomMac(), Addresses: []string{"10.1.0.50"}},
			}

			Expect(create(one)).To(Succeed())
			Expect(create(two)).To(MatchError(models.ErrAddressInUse))

			Expect(addressesOf("one")).To(Equal([]string{"10.1.0.50"}))
			expectNoInstance("two")
		})

		It("does not hand an auto address to a second instance when the first asked for it explicitly", func() {
			networkName := createNetwork("tenant", "10.1.0.0/24", models.IpamModeAuto)
			one := validInstance("one")
			one.Networks = []commands.CreateInstanceNetwork{
				{Identifier: networkName, MacAddress: randomMac(), Addresses: []string{"10.1.0.2"}},
			}
			two := validInstance("two")
			two.Networks = []commands.CreateInstanceNetwork{{Identifier: networkName, MacAddress: randomMac()}}

			Expect(create(one)).To(Succeed())
			Expect(create(two)).To(Succeed())

			Expect(addressesOf("two")).To(Equal([]string{"10.1.0.3"}))
		})

		It("gives an instance on an unmanaged network no addresses", func() {
			networkName := createNetwork("bare", "", models.IpamModeUnmanaged)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{{Identifier: networkName, MacAddress: randomMac()}}

			Expect(create(command)).To(Succeed())

			Expect(addressesOf("web")).To(BeEmpty())
		})

		It("refuses an address on an unmanaged network", func() {
			networkName := createNetwork("bare", "", models.IpamModeUnmanaged)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: networkName, MacAddress: randomMac(), Addresses: []string{"192.0.2.10"}},
			}

			Expect(create(command)).To(MatchError(models.ErrUnmanagedAddressSupplied))

			expectNoInstance("web")
		})

		It("keeps the networks in the order they were requested, with their mac addresses and aliases", func() {
			firstNetworkName := createNetwork("first", "10.1.0.0/24", models.IpamModeAuto)
			secondNetworkName := createNetwork("second", "10.2.0.0/24", models.IpamModeAuto)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: secondNetworkName, MacAddress: randomMac(), Aliases: []string{"db", "primary"}},
				{Identifier: firstNetworkName, MacAddress: randomMac()},
			}

			Expect(create(command)).To(Succeed())

			networks := inspect("web").Networks
			Expect(networks).To(HaveLen(2))
			Expect(networks[0].Network.GetName()).To(Equal("second"))
			Expect(networks[0].Adapter.GetMacAddress()).To(Equal(command.Networks[0].MacAddress))
			Expect(networks[0].Adapter.GetAliases()).To(Equal([]string{"db", "primary"}))
			Expect(networks[0].Addresses).To(Equal([]string{"10.2.0.2"}))
			Expect(networks[1].Network.GetName()).To(Equal("first"))
			Expect(networks[1].Adapter.GetMacAddress()).To(Equal(command.Networks[1].MacAddress))
			Expect(networks[1].Addresses).To(Equal([]string{"10.1.0.2"}))
		})

		It("refuses the same network listed twice and reserves nothing", func() {
			networkName := createNetwork("tenant", "10.1.0.0/24", models.IpamModeAuto)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: networkName, MacAddress: randomMac()},
				{Identifier: networkName, MacAddress: randomMac()},
			}

			Expect(create(command)).To(MatchError(models.ErrNetworkListedTwice))

			expectNoInstance("web")
			expectReserved(nodeID, 0, 0, 0)
		})

		It("refuses a network listed once by id and again by name", func() {
			networkID := submitNetwork(commands.CreateNetworkCommand{
				Name:      "tenant",
				Transport: commands.VlanTransport{VlanID: 4000},
				Subnet:    "10.1.0.0/24",
				IpamMode:  models.IpamModeAuto,
			})
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: networkID.String(), MacAddress: randomMac()},
				{Identifier: "tenant", MacAddress: randomMac()},
			}

			err := create(command)

			Expect(err).To(MatchError(models.ErrNetworkListedTwice))
			expectNoInstance("web")
		})

		It("leaves the node's capacity untouched when an address is refused", func() {
			networkName := createNetwork("tenant", "10.1.0.0/24", models.IpamModeManual)
			command := validInstance("web")
			command.Networks = []commands.CreateInstanceNetwork{
				{Identifier: networkName, MacAddress: randomMac(), Addresses: []string{"10.1.0.1"}},
			}

			Expect(create(command)).To(MatchError(models.ErrAddressIsGateway))

			expectReserved(nodeID, 0, 0, 0)
		})
	})
})

func createImage(ctx context.Context, env *integrationtest.Environment, name string) string {
	sum := sha256.Sum256([]byte(name))
	image := models.NewImage(
		uuid.New(),
		hex.EncodeToString(sum[:]),
		models.ImageTypeVMImage,
		"x86_64",
		&name,
		nil,
		nil,
		models.InitModeImage,
		1024,
	)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Images().Insert(image)
	})).To(Succeed())

	return name
}

func randomMac() string {
	id := uuid.New()

	return fmt.Sprintf("02:%02x:%02x:%02x:%02x:%02x", id[0], id[1], id[2], id[3], id[4])
}
