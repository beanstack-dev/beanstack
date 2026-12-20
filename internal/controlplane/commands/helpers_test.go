//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func newEnvironment(specCtx SpecContext) (*integrationtest.Environment, context.Context) {
	env, err := integrationtest.NewEnvironment(database)
	Expect(err).NotTo(HaveOccurred())

	DeferCleanup(func(cleanupCtx SpecContext) {
		Expect(database.Reset(cleanupCtx)).To(Succeed())
	})

	return env, context.WithoutCancel(specCtx)
}

func saveNode(ctx context.Context, env *integrationtest.Environment, address string) *models.Node {
	node := models.NewNode("machine-"+uuid.NewString()[:8], []byte(uuid.NewString()), address, 4547, 4548, "default", "x86_64", 8, 16*gib, 200*gib)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Nodes().Insert(node)
	})).To(Succeed())

	return node
}

func saveNetwork(ctx context.Context, env *integrationtest.Environment, name string, vlanID uint32, subnet string, ipamMode models.IpamMode) *models.Network {
	network := models.NewNetwork(uuid.New(), name, models.NewVlanDetails(vlanID), false, subnet, ipamMode, models.DNSModeDefault, nil, nil)
	network.SetStatus(models.NetworkStatusReady)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Networks().Insert(network)
	})).To(Succeed())

	return network
}

func savePool(ctx context.Context, env *integrationtest.Environment, name string, details models.PoolDetails) *models.Pool {
	pool := models.NewPool(uuid.New(), name, details)
	pool.SetStatus(models.PoolStatusReady)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Pools().Insert(pool)
	})).To(Succeed())

	return pool
}

func saveVolume(ctx context.Context, env *integrationtest.Environment, name string, poolID uuid.UUID, nodeID *uuid.UUID, content models.VolumeContent) *models.Volume {
	volume := models.NewVolume(uuid.New(), name, uuid.NewString()[:20], poolID, nodeID, 10*gib, content)
	volume.SetStatus(models.VolumeStatusReady)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Volumes().Insert(volume)
	})).To(Succeed())

	return volume
}

func saveInstance(ctx context.Context, env *integrationtest.Environment, name string, nodeID uuid.UUID, imageID uuid.UUID, desiredState models.InstanceState, details models.InstanceDetails, networkIDs ...uuid.UUID) *models.Instance {
	instance := models.NewInstance(uuid.New(), name, desiredState, nodeID, imageID, "default", "x86_64", "", 1, baselineRAM, baselineDisk, false, networkIDs, details, uuid.NewString())

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Instances().Insert(instance)

		for _, networkID := range networkIDs {
			dbContext.NetworkAdapters().Insert(models.NewNetworkAdapter(instance.GetID(), networkID, randomMac(), nil))
		}
	})).To(Succeed())

	return instance
}

func saveImageNamed(ctx context.Context, env *integrationtest.Environment, name string) uuid.UUID {
	createImage(ctx, env, name)

	return imageID(ctx, env, name)
}

func imageID(ctx context.Context, env *integrationtest.Environment, name string) uuid.UUID {
	id, err := env.IdentifierLookup.ImageID(ctx, name)
	Expect(err).NotTo(HaveOccurred())

	return id
}

func savePlacedInstance(ctx context.Context, env *integrationtest.Environment, name string, nodeID uuid.UUID, imageID uuid.UUID, details models.InstanceDetails, networkIDs ...uuid.UUID) *models.Instance {
	instance := saveInstance(ctx, env, name, nodeID, imageID, models.InstanceStateRunning, details, networkIDs...)

	instance.SetReservationStatus(models.ReservationStatusPlaced)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Instances().Update(instance)
	})).To(Succeed())

	return instance
}

func adapterOfInstance(ctx context.Context, env *integrationtest.Environment, instanceID uuid.UUID) *models.NetworkAdapter {
	dbContext, err := env.DBFactory.NewContext(ctx)
	Expect(err).NotTo(HaveOccurred())

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instanceID))
	Expect(err).NotTo(HaveOccurred())

	return adapter
}

func vipByID(ctx context.Context, env *integrationtest.Environment, vipID uuid.UUID) *models.IPAddress {
	dbContext, err := env.DBFactory.NewContext(ctx)
	Expect(err).NotTo(HaveOccurred())

	vip, err := dbContext.IPAddresses().Find(ctx, vipID)
	Expect(err).NotTo(HaveOccurred())

	return vip
}

func saveVip(ctx context.Context, env *integrationtest.Environment, name string, networkID *uuid.UUID, address string) *models.IPAddress {
	vip := models.NewFloatingIPAddress(name, networkID, address)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.IPAddresses().Insert(vip)
	})).To(Succeed())

	return vip
}

type instanceKind struct {
	name            string
	operationPrefix string
	details         func(kernelImageID uuid.UUID) models.InstanceDetails
}

var instanceKinds = []instanceKind{
	{
		name:            "virtual machine",
		operationPrefix: "vm",
		details:         func(uuid.UUID) models.InstanceDetails { return models.NewVMDetails("", "", "", "") },
	},
	{
		name:            "micro vm",
		operationPrefix: "microvm",
		details: func(kernelImageID uuid.UUID) models.InstanceDetails {
			return models.NewMicroVMDetails(kernelImageID, "", "", "", "")
		},
	},
	{
		name:            "container",
		operationPrefix: "container",
		details:         func(uuid.UUID) models.InstanceDetails { return models.NewContainerDetails(nil) },
	},
}

func saveNodeWithAgent(ctx context.Context, env *integrationtest.Environment, address string) (*models.Node, *integrationtest.Agent) {
	agent := env.StartAgent()

	DeferCleanup(agent.Stop)

	node := models.NewNode("machine-"+uuid.NewString()[:8], []byte(uuid.NewString()), address, agent.Port(), 4548, "default", "x86_64", 8, 16*gib, 200*gib)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Nodes().Insert(node)
	})).To(Succeed())

	return node, agent
}

func instanceByID(ctx context.Context, env *integrationtest.Environment, instanceID uuid.UUID) (*models.Instance, error) {
	dbContext, err := env.DBFactory.NewContext(ctx)
	Expect(err).NotTo(HaveOccurred())

	return dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
}
