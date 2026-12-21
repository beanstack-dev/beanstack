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

var _ = Describe("creating a container", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	create := func(command commands.CreateContainerCommand) error {
		_, err := commands.NewCreateContainerHandler(env.DBFactory, env.Reconciler).Handle(ctx, command)

		return err
	}

	It("stores the container with its networks and adapters and hands it to the reconciler", func() {
		networkID := uuid.New()
		adapterID := uuid.New()
		command := commands.CreateContainerCommand{
			ID:               uuid.New(),
			Image:            "alpine",
			Hostname:         "web",
			MemoryLimitBytes: 1 << 29,
			Process:          models.NewContainerProcess([]string{"/bin/sh"}, "/", nil, nil, nil),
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

		container, err := dbContext.Containers().Find(ctx, command.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(container.GetImage()).To(Equal("alpine"))
		Expect(container.GetHostName()).To(Equal("web"))
		Expect(container.GetNetworkOrder()).To(Equal([]uuid.UUID{adapterID}))

		adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithContainerID(command.ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(adapters).To(HaveLen(1))
		Expect(adapters[0].GetNetworkID()).To(Equal(networkID))
		Expect(env.Reconciler.CreatedContainers()).To(Equal([]integrationtest.InstanceCreation{{ID: command.ID, StartImmediately: true}}))
	})

	It("refuses an id that is taken and hands nothing more to the reconciler", func() {
		id := uuid.New()
		Expect(create(commands.CreateContainerCommand{ID: id, Image: "alpine"})).To(Succeed())

		err := create(commands.CreateContainerCommand{ID: id, Image: "busybox"})

		Expect(err).To(MatchError(models.ErrContainerIDTaken))
		Expect(env.Reconciler.CreatedContainers()).To(HaveLen(1))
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

				results <- create(commands.CreateContainerCommand{ID: id, Image: "alpine"})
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

			Expect(err).To(MatchError(models.ErrContainerIDTaken))
		}

		Expect(succeeded).To(Equal(1))
		Expect(env.Reconciler.CreatedContainers()).To(HaveLen(1))
	})
})
