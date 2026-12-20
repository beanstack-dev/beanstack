//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func newEnvironment(specCtx SpecContext) (*integrationtest.Environment, context.Context) {
	env, err := integrationtest.NewEnvironment(database)
	Expect(err).NotTo(HaveOccurred())

	return env, context.WithoutCancel(specCtx)
}

func saveNode(ctx context.Context, env *integrationtest.Environment, address string, healthPort int, nodePool string) *models.Node {
	node := models.NewNode("machine-"+uuid.NewString()[:8], []byte(uuid.NewString()), address, 4547, healthPort, nodePool, "x86_64", 8, 16<<30, 200<<30)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Nodes().Insert(node)
	})).To(Succeed())

	return node
}

func saveNetwork(ctx context.Context, env *integrationtest.Environment, name string, vlanID uint32, subnet string) *models.Network {
	network := models.NewNetwork(uuid.New(), name, models.NewVlanDetails(vlanID), false, subnet, models.IpamModeAuto, models.DNSModeDefault, nil, nil)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Networks().Insert(network)
	})).To(Succeed())

	return network
}

func saveImage(ctx context.Context, env *integrationtest.Environment, name string) *models.Image {
	sum := sha256.Sum256([]byte(name))
	image := models.NewImage(uuid.New(), hex.EncodeToString(sum[:]), models.ImageTypeVMImage, "x86_64", &name, nil, nil, models.InitModeImage, 1024)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Images().Insert(image)
	})).To(Succeed())

	return image
}

func savePool(ctx context.Context, env *integrationtest.Environment, name string) *models.Pool {
	pool := models.NewPool(uuid.New(), name, models.NewLocalPoolDetails())

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Pools().Insert(pool)
	})).To(Succeed())

	return pool
}

func saveVolume(ctx context.Context, env *integrationtest.Environment, name string, poolID uuid.UUID) *models.Volume {
	volume := models.NewVolume(uuid.New(), name, uuid.NewString()[:20], poolID, nil, 10<<30, models.VolumeContentBlock)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Volumes().Insert(volume)
	})).To(Succeed())

	return volume
}

type savedInstance struct {
	Instance *models.Instance
	Adapters map[uuid.UUID]*models.NetworkAdapter
}

func saveInstance(ctx context.Context, env *integrationtest.Environment, name string, nodeID uuid.UUID, imageID uuid.UUID, networkIDs ...uuid.UUID) savedInstance {
	return saveInstanceWithAliases(ctx, env, name, nodeID, imageID, nil, networkIDs...)
}

func saveInstanceWithAliases(ctx context.Context, env *integrationtest.Environment, name string, nodeID uuid.UUID, imageID uuid.UUID, aliases []string, networkIDs ...uuid.UUID) savedInstance {
	instance := models.NewInstance(
		uuid.New(),
		name,
		models.InstanceStateRunning,
		nodeID,
		imageID,
		"default",
		"x86_64",
		"",
		1,
		1<<30,
		10<<30,
		false,
		networkIDs,
		models.NewVMDetails("", "", "", ""),
		uuid.NewString(),
	)

	adapters := map[uuid.UUID]*models.NetworkAdapter{}

	for _, networkID := range networkIDs {
		adapters[networkID] = models.NewNetworkAdapter(instance.GetID(), networkID, randomMac(), aliases)
	}

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.Instances().Insert(instance)

		for _, adapter := range adapters {
			dbContext.NetworkAdapters().Insert(adapter)
		}
	})).To(Succeed())

	return savedInstance{Instance: instance, Adapters: adapters}
}

func saveAddress(ctx context.Context, env *integrationtest.Environment, networkID uuid.UUID, adapterID uuid.UUID, address string) {
	ipAddress := models.NewIPAddress(networkID, address)
	ipAddress.SetNetworkAdapterID(&adapterID)

	Expect(env.Save(ctx, func(dbContext db.Context) {
		dbContext.IPAddresses().Insert(ipAddress)
	})).To(Succeed())
}

func randomMac() string {
	id := uuid.New()

	return fmt.Sprintf("02:%02x:%02x:%02x:%02x:%02x", id[0], id[1], id[2], id[3], id[4])
}
