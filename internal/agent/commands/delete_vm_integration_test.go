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
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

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
