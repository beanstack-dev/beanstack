//go:build integration

package commands_test

import (
	"beanstack/api/types"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/models"
	"beanstack/internal/agent/repositories"
	"context"
	"errors"
	"sync"
	"time"

	"connectrpc.com/connect"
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

var _ = Describe("starting, stopping and restarting a vm", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("starts the vm on the qemu manager", func() {
		id := uuid.NewString()

		_, err := commands.NewStartVMHandler(env.Endpoints()).Handle(ctx, commands.StartVMCommand{ID: id})

		Expect(err).NotTo(HaveOccurred())
		Expect(env.Managers.Calls()).To(Equal([]integrationtest.ManagerCall{{Manager: integrationtest.QemuManager, Operation: "StartVM", Subject: id}}))
	})

	It("stops the vm on the qemu manager", func() {
		id := uuid.NewString()

		_, err := commands.NewStopVMHandler(env.Endpoints()).Handle(ctx, commands.StopVMCommand{ID: id})

		Expect(err).NotTo(HaveOccurred())
		Expect(env.Managers.Calls()).To(Equal([]integrationtest.ManagerCall{{Manager: integrationtest.QemuManager, Operation: "StopVM", Subject: id}}))
	})

	It("restarts the vm on the qemu manager", func() {
		id := uuid.NewString()

		_, err := commands.NewRestartVMHandler(env.Endpoints()).Handle(ctx, commands.RestartVMCommand{ID: id})

		Expect(err).NotTo(HaveOccurred())
		Expect(env.Managers.Calls()).To(Equal([]integrationtest.ManagerCall{{Manager: integrationtest.QemuManager, Operation: "RestartVM", Subject: id}}))
	})

	It("answers that the manager is unavailable when it is not running", func() {
		Expect(env.Managers.Stop()).To(Succeed())

		_, err := commands.NewStartVMHandler(env.Endpoints()).Handle(ctx, commands.StartVMCommand{ID: uuid.NewString()})

		Expect(err).To(MatchError(models.ErrManagerUnavailable))
	})
})

var _ = Describe("deleting a vm", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	createWithNetwork := func() (uuid.UUID, uuid.UUID) {
		id := uuid.New()
		networkID := uuid.New()

		_, err := commands.NewCreateVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateVMCommand{
			ID:    id,
			Image: "debian",
			Networks: []commands.NetworkInfo{{
				AdapterID:     uuid.New(),
				NetworkID:     networkID,
				MACAddress:    "02:00:00:00:00:01",
				Details:       models.NewVlanDetails(100),
				Subnet:        "10.0.0.0/24",
				IPAMMode:      models.IpamModeAuto,
				DNSMode:       models.DNSModeDefault,
				ConfigVersion: 1,
			}},
		})
		Expect(err).NotTo(HaveOccurred())

		return id, networkID
	}

	deleteVM := func(id uuid.UUID) error {
		_, err := commands.NewDeleteVMHandler(env.DBFactory, env.Reconciler, env.EventFanout, env.Clock, env.Endpoints()).Handle(ctx, commands.DeleteVMCommand{ID: id.String()})

		return err
	}

	It("removes the vm and its adapters, hands its networks to the reconciler and publishes an event", func() {
		id, networkID := createWithNetwork()
		events := make(chan *types.Event, 1)
		env.EventFanout.Subscribe(events)

		Expect(deleteVM(id)).To(Succeed())

		dbContext, err := env.DBFactory.NewDbContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		_, err = dbContext.Vms().Find(ctx, id)
		Expect(err).To(MatchError(models.ErrVMNotFound))

		adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithVMID(id))
		Expect(err).NotTo(HaveOccurred())
		Expect(adapters).To(BeEmpty())

		Expect(env.Managers.CallsOf(integrationtest.QemuManager)).To(HaveLen(1))
		Expect(env.Managers.CallsOf(integrationtest.NetworkManager)).To(HaveLen(1))
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(Equal([][]uuid.UUID{{networkID}}))

		Eventually(events, time.Second).Should(Receive(WithTransform(func(event *types.Event) string {
			return event.GetInstanceEvent().GetInstanceId()
		}, Equal(id.String()))))
	})

	It("is satisfied by a vm the agent has no record of", func() {
		id := uuid.New()

		Expect(deleteVM(id)).To(Succeed())

		Expect(env.Managers.CallsOf(integrationtest.QemuManager)).To(HaveLen(1))
		Expect(env.Managers.CallsOf(integrationtest.NetworkManager)).To(BeEmpty())
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(BeEmpty())
	})

	It("keeps the vm when the network manager refuses to remove its adapter", func() {
		id, _ := createWithNetwork()

		env.Managers.Refuse(integrationtest.NetworkManager, connect.NewError(connect.CodeInternal, errors.New("no")))

		err := deleteVM(id)

		Expect(err).To(HaveOccurred())

		dbContext, dbErr := env.DBFactory.NewDbContext(ctx)
		Expect(dbErr).NotTo(HaveOccurred())

		_, findErr := dbContext.Vms().Find(ctx, id)
		Expect(findErr).NotTo(HaveOccurred())
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(BeEmpty())
	})

	It("keeps the vm when the qemu manager refuses to delete it", func() {
		id, _ := createWithNetwork()

		env.Managers.Refuse(integrationtest.QemuManager, connect.NewError(connect.CodeInternal, errors.New("no")))

		err := deleteVM(id)

		Expect(err).To(HaveOccurred())

		dbContext, dbErr := env.DBFactory.NewDbContext(ctx)
		Expect(dbErr).NotTo(HaveOccurred())

		_, findErr := dbContext.Vms().Find(ctx, id)
		Expect(findErr).NotTo(HaveOccurred())
		Expect(env.Managers.CallsOf(integrationtest.NetworkManager)).To(BeEmpty())
	})
})
