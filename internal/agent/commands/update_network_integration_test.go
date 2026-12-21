//go:build integration

package commands_test

import (
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/models"
	"beanstack/internal/agent/repositories"
	"context"
	"sync"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("updating a network", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	createVMOnNetwork := func() (uuid.UUID, uuid.UUID) {
		adapterID := uuid.New()
		networkID := uuid.New()

		_, err := commands.NewCreateVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateVMCommand{
			ID:    uuid.New(),
			Image: "debian",
			Networks: []commands.NetworkInfo{{
				AdapterID:      adapterID,
				NetworkID:      networkID,
				MACAddress:     "02:00:00:00:00:01",
				Details:        models.NewVlanDetails(100),
				Subnet:         "10.0.0.0/24",
				FixedAddresses: []string{"10.0.0.5"},
				IPAMMode:       models.IpamModeAuto,
				DNSMode:        models.DNSModeDefault,
				ConfigVersion:  5,
			}},
		})
		Expect(err).NotTo(HaveOccurred())

		return adapterID, networkID
	}

	networkOf := func(id uuid.UUID) *models.Network {
		dbContext, err := env.DBFactory.NewDbContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		network, err := dbContext.Networks().First(ctx, repositories.NewNetworkFilter().WithID(id))
		Expect(err).NotTo(HaveOccurred())

		return network
	}

	update := func(command commands.UpdateNetworkCommand) error {
		_, err := commands.NewUpdateNetworkHandler(env.DBFactory).Handle(ctx, command)

		return err
	}

	It("stores the new dns settings and config version", func() {
		_, networkID := createVMOnNetwork()

		Expect(update(commands.UpdateNetworkCommand{NetworkID: networkID, DNSMode: models.DNSModeCustom, DNSNameservers: []string{"10.0.0.2"}, ConfigVersion: 6})).To(Succeed())

		network := networkOf(networkID)
		Expect(network.GetDNSMode()).To(Equal(models.DNSModeCustom))
		Expect(network.GetDNSNameservers()).To(Equal([]string{"10.0.0.2"}))
		Expect(network.GetConfigVersion()).To(Equal(uint64(6)))
	})

	It("ignores an update that is older than what the node has", func() {
		_, networkID := createVMOnNetwork()

		Expect(update(commands.UpdateNetworkCommand{NetworkID: networkID, DNSMode: models.DNSModeNone, ConfigVersion: 4})).To(Succeed())

		network := networkOf(networkID)
		Expect(network.GetDNSMode()).To(Equal(models.DNSModeDefault))
		Expect(network.GetConfigVersion()).To(Equal(uint64(5)))
	})

	It("does nothing for a network that is not on this node", func() {
		Expect(update(commands.UpdateNetworkCommand{NetworkID: uuid.New(), DNSMode: models.DNSModeNone, ConfigVersion: 9})).To(Succeed())
	})

	It("answers every one of several updates at the same time with success or a concurrent update, and keeps the newest one that succeeded", func() {
		_, networkID := createVMOnNetwork()
		versions := []uint64{6, 7, 8, 9, 10, 11, 12, 13}
		results := make(map[uint64]error, len(versions))

		var (
			group sync.WaitGroup
			mutex sync.Mutex
		)

		for _, version := range versions {
			group.Add(1)

			go func() {
				defer group.Done()

				err := update(commands.UpdateNetworkCommand{NetworkID: networkID, DNSMode: models.DNSModeCustom, DNSNameservers: []string{"10.0.0.2"}, ConfigVersion: version})

				mutex.Lock()
				defer mutex.Unlock()

				results[version] = err
			}()
		}

		group.Wait()

		newestSucceeded := uint64(0)

		for version, err := range results {
			if err != nil {
				Expect(err).To(MatchError(models.ErrConcurrentUpdate))

				continue
			}

			newestSucceeded = max(newestSucceeded, version)
		}

		Expect(networkOf(networkID).GetConfigVersion()).To(Equal(newestSucceeded))
	})
})
