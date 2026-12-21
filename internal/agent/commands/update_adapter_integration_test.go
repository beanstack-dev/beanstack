//go:build integration

package commands_test

import (
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/models"
	"beanstack/internal/agent/repositories"
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("updating a network adapter", func() {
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
				AdapterID:            adapterID,
				NetworkID:            networkID,
				MACAddress:           "02:00:00:00:00:01",
				Details:              models.NewVlanDetails(100),
				Subnet:               "10.0.0.0/24",
				FixedAddresses:       []string{"10.0.0.5"},
				IPAMMode:             models.IpamModeAuto,
				DNSMode:              models.DNSModeDefault,
				AdapterConfigVersion: 5,
				ConfigVersion:        5,
			}},
		})
		Expect(err).NotTo(HaveOccurred())

		return adapterID, networkID
	}

	adapterOf := func(id uuid.UUID) *models.NetworkAdapter {
		dbContext, err := env.DBFactory.NewDbContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithID(id))
		Expect(err).NotTo(HaveOccurred())

		return adapter
	}

	update := func(command commands.UpdateAdapterCommand) error {
		_, err := commands.NewUpdateAdapterHandler(env.DBFactory, env.Reconciler).Handle(ctx, command)

		return err
	}

	It("stores the new addresses and config version and has the reconciler ensure the adapter", func() {
		adapterID, _ := createVMOnNetwork()

		Expect(update(commands.UpdateAdapterCommand{AdapterID: adapterID, FixedAddresses: []string{"10.0.0.6"}, FloatingAddresses: []string{"10.0.0.50"}, ConfigVersion: 6})).To(Succeed())

		adapter := adapterOf(adapterID)
		Expect(adapter.GetFixedAddresses()).To(Equal([]string{"10.0.0.6"}))
		Expect(adapter.GetFloatingAddresses()).To(Equal([]string{"10.0.0.50"}))
		Expect(adapter.GetConfigVersion()).To(Equal(uint64(6)))
		Expect(env.Reconciler.EnsuredAdapters()).To(Equal([]uuid.UUID{adapterID}))
	})

	It("ignores an update that is older than what the node has and ensures nothing", func() {
		adapterID, _ := createVMOnNetwork()

		Expect(update(commands.UpdateAdapterCommand{AdapterID: adapterID, FixedAddresses: []string{"10.0.0.6"}, ConfigVersion: 4})).To(Succeed())

		adapter := adapterOf(adapterID)
		Expect(adapter.GetFixedAddresses()).To(Equal([]string{"10.0.0.5"}))
		Expect(adapter.GetConfigVersion()).To(Equal(uint64(5)))
		Expect(env.Reconciler.EnsuredAdapters()).To(BeEmpty())
	})

	It("answers with an error for an adapter the node does not have", func() {
		err := update(commands.UpdateAdapterCommand{AdapterID: uuid.New(), ConfigVersion: 9})

		Expect(err).To(MatchError(models.ErrNetworkAdapterNotFound))
		Expect(env.Reconciler.EnsuredAdapters()).To(BeEmpty())
	})

	It("keeps the new addresses and passes on the failure when the reconciler cannot ensure the adapter", func() {
		adapterID, _ := createVMOnNetwork()
		failure := errors.New("no")
		env.Reconciler.FailEnsuringAdaptersWith(failure)

		err := update(commands.UpdateAdapterCommand{AdapterID: adapterID, FixedAddresses: []string{"10.0.0.6"}, ConfigVersion: 6})

		Expect(err).To(MatchError(failure))
		Expect(adapterOf(adapterID).GetFixedAddresses()).To(Equal([]string{"10.0.0.6"}))
	})

	It("answers every one of several updates at the same time with success or a concurrent update, and keeps the newest one that succeeded", func() {
		adapterID, _ := createVMOnNetwork()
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

				err := update(commands.UpdateAdapterCommand{AdapterID: adapterID, FixedAddresses: []string{"10.0.0.6"}, ConfigVersion: version})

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

		Expect(adapterOf(adapterID).GetConfigVersion()).To(Equal(newestSucceeded))
	})
})
