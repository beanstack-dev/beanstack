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

const gib = uint64(1) << 30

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
		image     string
		nodeCount int
		vlanID    uint32
	)

	BeforeEach(func(specCtx SpecContext) {
		var err error

		env, err = integrationtest.NewEnvironment(database, GinkgoT().TempDir())
		Expect(err).NotTo(HaveOccurred())

		ctx = env.Context(context.WithoutCancel(specCtx))
		nodeCount = 0
		vlanID = 100

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(env.Close()).To(Succeed())
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})

		image = createImage(ctx, env, "debian")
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

		_, err := commands.HandleCreateNetwork(ctx, command)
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

	createLocalNetwork := func(name string, node uuid.UUID) string {
		submitNetwork(commands.CreateNetworkCommand{
			Name:      name,
			Transport: commands.LocalTransport{},
			IpamMode:  models.IpamModeManual,
			Node:      node.String(),
		})

		return name
	}

	instance := func(name string, cpu uint32, networks ...commands.CreateInstanceNetwork) commands.CreateInstanceCommand {
		return commands.CreateInstanceCommand{
			ID:           uuid.New(),
			Name:         name,
			Image:        image,
			Arch:         "x86_64",
			CPUCount:     cpu,
			RAMBytes:     gib,
			DiskBytes:    10 * gib,
			DesiredState: models.InstanceStateRunning,
			Networks:     networks,
			Details:      commands.VMDetails{},
		}
	}

	on := func(network string, addresses ...string) commands.CreateInstanceNetwork {
		return commands.CreateInstanceNetwork{
			Identifier: network,
			MacAddress: randomMac(),
			Addresses:  addresses,
		}
	}

	create := func(command commands.CreateInstanceCommand) error {
		_, err := commands.HandleCreateInstance(ctx, command)

		return err
	}

	inspect := func(name string) queries.InspectInstanceResult {
		result, err := queries.HandleInspectInstance(ctx, queries.InspectInstanceQuery{Identifier: name})
		Expect(err).NotTo(HaveOccurred())

		return result
	}

	expectNoInstance := func(name string) {
		_, err := queries.HandleInspectInstance(ctx, queries.InspectInstanceQuery{Identifier: name})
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
			node := defaultNode()
			command := instance("web", 2)

			Expect(create(command)).To(Succeed())

			result := inspect("web")
			Expect(result.Instance.GetID()).To(Equal(command.ID))
			Expect(result.Instance.GetNodeID()).To(Equal(node))
			Expect(result.Instance.GetReservationStatus()).To(Equal(models.ReservationStatusConfirmed))
			Expect(result.Instance.GetDesiredState()).To(Equal(models.InstanceStateRunning))
			expectReserved(node, 2, gib, 10*gib)
			Expect(env.Reconciler.CreatedInstances()).To(Equal([]uuid.UUID{command.ID}))
		})

		It("refuses with insufficient capacity when no node has room, and records nothing", func() {
			node := defaultNode()

			Expect(create(instance("big", 8))).To(MatchError(models.ErrInsufficientCapacity))

			expectNoInstance("big")
			expectReserved(node, 0, 0, 0)
			Expect(env.Reconciler.CreatedInstances()).To(BeEmpty())
		})

		It("refuses with insufficient capacity when there is no node at all", func() {
			Expect(create(instance("web", 1))).To(MatchError(models.ErrInsufficientCapacity))
		})

		It("counts what earlier instances reserved, filling a node exactly", func() {
			node := defaultNode()

			Expect(create(instance("one", 2))).To(Succeed())
			Expect(create(instance("two", 2))).To(Succeed())
			Expect(create(instance("three", 1))).To(MatchError(models.ErrInsufficientCapacity))

			expectReserved(node, 4, 2*gib, 20*gib)
		})

		It("refuses when memory runs out even though cpus are free", func() {
			addNode(nodeSpec{cpu: 16, ram: gib + gib/2, disk: 100 * gib})

			Expect(create(instance("one", 1))).To(Succeed())
			Expect(create(instance("two", 1))).To(MatchError(models.ErrInsufficientCapacity))
		})

		It("places only on nodes of the requested architecture", func() {
			addNode(nodeSpec{arch: "aarch64", nodePool: "default", cpu: 64, ram: 64 * gib, disk: gib * 1000})

			Expect(create(instance("web", 1))).To(MatchError(models.ErrInsufficientCapacity))
		})

		It("places only in the requested node pool", func() {
			defaultNode()

			gpu := addNode(nodeSpec{nodePool: "gpu", cpu: 4, ram: 8 * gib, disk: 100 * gib})

			command := instance("trainer", 1)
			command.NodePool = "gpu"

			Expect(create(command)).To(Succeed())
			Expect(inspect("trainer").Instance.GetNodeID()).To(Equal(gpu))
		})

		It("refuses a node pool no node belongs to", func() {
			defaultNode()

			command := instance("trainer", 1)
			command.NodePool = "gpu"

			Expect(create(command)).To(MatchError(models.ErrInsufficientCapacity))
		})

		It("refuses a second instance with the same name and keeps the first one's reservation only", func() {
			node := defaultNode()
			first := instance("web", 1)

			Expect(create(first)).To(Succeed())
			Expect(create(instance("web", 1))).To(MatchError(models.ErrInstanceNameTaken))

			Expect(inspect("web").Instance.GetID()).To(Equal(first.ID))
			expectReserved(node, 1, gib, 10*gib)
		})

		It("refuses an unknown image and reserves nothing", func() {
			node := defaultNode()
			command := instance("web", 1)
			command.Image = "no-such-image"

			Expect(create(command)).To(MatchError(models.ErrImageNotFound))

			expectNoInstance("web")
			expectReserved(node, 0, 0, 0)
		})

		It("refuses an unknown network and reserves nothing", func() {
			node := defaultNode()

			Expect(create(instance("web", 1, on("no-such-network")))).To(MatchError(models.ErrNetworkNotFound))

			expectNoInstance("web")
			expectReserved(node, 0, 0, 0)
		})
	})

	Describe("node pins from local networks", func() {
		It("places it on the local network's node even when another node has more room", func() {
			small := addNode(nodeSpec{cpu: 2, ram: 2 * gib, disk: 20 * gib})
			addNode(nodeSpec{cpu: 64, ram: 256 * gib, disk: 1000 * gib})

			local := createLocalNetwork("local", small)

			Expect(create(instance("web", 1, on(local, "192.0.2.10")))).To(Succeed())

			Expect(inspect("web").Instance.GetNodeID()).To(Equal(small))
		})

		It("refuses networks pinned to different nodes", func() {
			first := defaultNode()
			second := defaultNode()
			a := createLocalNetwork("a", first)
			b := createLocalNetwork("b", second)

			err := create(instance("web", 1, on(a, "192.0.2.10"), on(b, "192.0.2.11")))

			Expect(err).To(MatchError(models.ErrConflictingNodePins))
			expectNoInstance("web")
		})

		It("accepts two local networks pinned to the same node", func() {
			node := defaultNode()
			a := createLocalNetwork("a", node)
			b := createLocalNetwork("b", node)

			Expect(create(instance("web", 1, on(a, "192.0.2.10"), on(b, "192.0.2.11")))).To(Succeed())
			Expect(inspect("web").Instance.GetNodeID()).To(Equal(node))
		})

		It("refuses with insufficient capacity when the pinned node is full instead of placing it elsewhere", func() {
			small := addNode(nodeSpec{cpu: 1, ram: 8 * gib, disk: 100 * gib})
			roomy := defaultNode()

			local := createLocalNetwork("local", small)

			Expect(create(instance("web", 2, on(local, "192.0.2.10")))).To(MatchError(models.ErrInsufficientCapacity))

			expectReserved(small, 0, 0, 0)
			expectReserved(roomy, 0, 0, 0)
		})
	})

	Describe("networks and addresses", func() {
		var node uuid.UUID

		BeforeEach(func() {
			node = defaultNode()
		})

		It("gives auto-addressed instances the lowest free addresses after the gateway", func() {
			network := createNetwork("tenant", "10.1.0.0/24", models.IpamModeAuto)

			Expect(create(instance("one", 1, on(network)))).To(Succeed())
			Expect(create(instance("two", 1, on(network)))).To(Succeed())

			Expect(addressesOf("one")).To(Equal([]string{"10.1.0.2"}))
			Expect(addressesOf("two")).To(Equal([]string{"10.1.0.3"}))
		})

		It("refuses once the subnet is exhausted, never handing out the broadcast address", func() {
			network := createNetwork("tiny", "10.2.0.0/30", models.IpamModeAuto)

			Expect(create(instance("one", 1, on(network)))).To(Succeed())
			Expect(create(instance("two", 1, on(network)))).To(MatchError(models.ErrSubnetExhausted))

			Expect(addressesOf("one")).To(Equal([]string{"10.2.0.2"}))
			expectNoInstance("two")
		})

		It("gives a manually addressed instance exactly the addresses it asked for", func() {
			network := createNetwork("tenant", "10.1.0.0/24", models.IpamModeManual)

			Expect(create(instance("web", 1, on(network, "10.1.0.50", "10.1.0.51")))).To(Succeed())

			Expect(addressesOf("web")).To(ConsistOf("10.1.0.50", "10.1.0.51"))
		})

		It("gives an instance on a manual network that asked for no address none at all", func() {
			network := createNetwork("tenant", "10.1.0.0/24", models.IpamModeManual)

			Expect(create(instance("web", 1, on(network)))).To(Succeed())

			Expect(addressesOf("web")).To(BeEmpty())
		})

		DescribeTable("refuses a requested address beanstack must not hand out",
			func(address string, expected error) {
				network := createNetwork("tenant", "10.1.0.0/24", models.IpamModeManual)

				Expect(create(instance("web", 1, on(network, address)))).To(MatchError(expected))

				expectNoInstance("web")
			},
			Entry("not an address", "ten.one", models.ErrAddressInvalid),
			Entry("outside the subnet", "10.9.0.5", models.ErrAddressOutsideSubnet),
			Entry("the network address", "10.1.0.0", models.ErrAddressIsNetworkAddress),
			Entry("the gateway", "10.1.0.1", models.ErrAddressIsGateway),
			Entry("the broadcast address", "10.1.0.255", models.ErrAddressIsBroadcast),
		)

		It("refuses an address another instance holds", func() {
			network := createNetwork("tenant", "10.1.0.0/24", models.IpamModeManual)

			Expect(create(instance("one", 1, on(network, "10.1.0.50")))).To(Succeed())
			Expect(create(instance("two", 1, on(network, "10.1.0.50")))).To(MatchError(models.ErrAddressInUse))

			Expect(addressesOf("one")).To(Equal([]string{"10.1.0.50"}))
			expectNoInstance("two")
		})

		It("does not hand an auto address to a second instance when the first asked for it explicitly", func() {
			network := createNetwork("tenant", "10.1.0.0/24", models.IpamModeAuto)

			Expect(create(instance("one", 1, on(network, "10.1.0.2")))).To(Succeed())
			Expect(create(instance("two", 1, on(network)))).To(Succeed())

			Expect(addressesOf("two")).To(Equal([]string{"10.1.0.3"}))
		})

		It("gives an instance on an unmanaged network no addresses", func() {
			network := createNetwork("bare", "", models.IpamModeUnmanaged)

			Expect(create(instance("web", 1, on(network)))).To(Succeed())

			Expect(addressesOf("web")).To(BeEmpty())
		})

		It("refuses an address on an unmanaged network", func() {
			network := createNetwork("bare", "", models.IpamModeUnmanaged)

			Expect(create(instance("web", 1, on(network, "192.0.2.10")))).To(MatchError(models.ErrUnmanagedAddressSupplied))

			expectNoInstance("web")
		})

		It("keeps the networks in the order they were requested, with their mac addresses and aliases", func() {
			first := createNetwork("first", "10.1.0.0/24", models.IpamModeAuto)
			second := createNetwork("second", "10.2.0.0/24", models.IpamModeAuto)
			onFirst := on(first)
			onSecond := on(second)
			onSecond.Aliases = []string{"db", "primary"}

			Expect(create(instance("web", 1, onSecond, onFirst))).To(Succeed())

			networks := inspect("web").Networks
			Expect(networks).To(HaveLen(2))
			Expect(networks[0].Network.GetName()).To(Equal("second"))
			Expect(networks[0].Adapter.GetMacAddress()).To(Equal(onSecond.MacAddress))
			Expect(networks[0].Adapter.GetAliases()).To(Equal([]string{"db", "primary"}))
			Expect(networks[0].Addresses).To(Equal([]string{"10.2.0.2"}))
			Expect(networks[1].Network.GetName()).To(Equal("first"))
			Expect(networks[1].Adapter.GetMacAddress()).To(Equal(onFirst.MacAddress))
			Expect(networks[1].Addresses).To(Equal([]string{"10.1.0.2"}))
		})

		It("leaves the node's capacity untouched when an address is refused", func() {
			network := createNetwork("tenant", "10.1.0.0/24", models.IpamModeManual)

			Expect(create(instance("web", 1, on(network, "10.1.0.1")))).To(MatchError(models.ErrAddressIsGateway))

			expectReserved(node, 0, 0, 0)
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
