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

var _ = Describe("creating a vm", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	create := func(command commands.CreateVMCommand) error {
		_, err := commands.NewCreateVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, command)

		return err
	}

	It("stores the vm with its networks and adapters and hands it to the reconciler", func() {
		networkID := uuid.New()
		adapterID := uuid.New()
		command := commands.CreateVMCommand{
			ID:               uuid.New(),
			Image:            "debian",
			CPUCores:         2,
			RAMBytes:         1 << 30,
			DiskBytes:        10 << 30,
			StartImmediately: true,
			Networks: []commands.NetworkInfo{{
				AdapterID:      adapterID,
				NetworkID:      networkID,
				MACAddress:     "02:00:00:00:00:01",
				Details:        models.NewVlanDetails(100),
				Subnet:         "10.0.0.0/24",
				FixedAddresses: []string{"10.0.0.5"},
				IPAMMode:       models.IpamModeAuto,
				DNSMode:        models.DNSModeDefault,
				ConfigVersion:  1,
			}},
		}

		Expect(create(command)).To(Succeed())

		dbContext, err := env.DBFactory.NewDbContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		vm, err := dbContext.Vms().Find(ctx, command.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(vm.GetImage()).To(Equal("debian"))
		Expect(vm.GetNetworkOrder()).To(Equal([]uuid.UUID{adapterID}))

		adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithVMID(command.ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(adapters).To(HaveLen(1))
		Expect(adapters[0].GetNetworkID()).To(Equal(networkID))
		Expect(env.Reconciler.CreatedVMs()).To(Equal([]integrationtest.InstanceCreation{{ID: command.ID, StartImmediately: true}}))
	})

	It("refuses an id that is taken and hands nothing more to the reconciler", func() {
		id := uuid.New()
		Expect(create(commands.CreateVMCommand{ID: id, Image: "debian"})).To(Succeed())

		err := create(commands.CreateVMCommand{ID: id, Image: "alpine"})

		Expect(err).To(MatchError(models.ErrVMIDTaken))
		Expect(env.Reconciler.CreatedVMs()).To(HaveLen(1))
	})

	It("lets exactly one of several creations of the same id succeed", func() {
		id := uuid.New()
		attempts := 8
		results := make(chan error, attempts)

		var group sync.WaitGroup

		for range attempts {
			group.Add(1)

			go func() {
				defer group.Done()

				results <- create(commands.CreateVMCommand{ID: id, Image: "debian"})
			}()
		}

		group.Wait()
		close(results)

		succeeded := 0

		for err := range results {
			if err == nil {
				succeeded++

				continue
			}

			Expect(err).To(MatchError(models.ErrVMIDTaken))
		}

		Expect(succeeded).To(Equal(1))
		Expect(env.Reconciler.CreatedVMs()).To(HaveLen(1))
	})
})
