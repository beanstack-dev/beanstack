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

var _ = Describe("deleting a microvm", func() {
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

		_, err := commands.NewCreateMicroVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateMicroVMCommand{
			ID:    id,
			Image: "alpine",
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

	deleteMicroVM := func(id uuid.UUID) error {
		_, err := commands.NewDeleteMicroVMHandler(env.DBFactory, env.Reconciler, env.EventFanout, env.Clock, env.Endpoints()).Handle(ctx, commands.DeleteMicroVMCommand{ID: id.String()})

		return err
	}

	It("removes the microvm and its adapters, hands its networks to the reconciler and publishes an event", func() {
		id, networkID := createWithNetwork()
		events := make(chan *types.Event, 1)
		env.EventFanout.Subscribe(events)

		Expect(deleteMicroVM(id)).To(Succeed())

		dbContext, err := env.DBFactory.NewDbContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		_, err = dbContext.MicroVms().Find(ctx, id)
		Expect(err).To(MatchError(models.ErrMicroVMNotFound))

		adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithMicroVMID(id))
		Expect(err).NotTo(HaveOccurred())
		Expect(adapters).To(BeEmpty())

		Expect(env.Managers.CallsOf(integrationtest.MicroVMManager)).To(HaveLen(1))
		Expect(env.Managers.CallsOf(integrationtest.NetworkManager)).To(HaveLen(1))
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(Equal([][]uuid.UUID{{networkID}}))

		Eventually(events, time.Second).Should(Receive(WithTransform(func(event *types.Event) string {
			return event.GetInstanceEvent().GetInstanceId()
		}, Equal(id.String()))))
	})

	It("is satisfied by a microvm the agent has no record of", func() {
		id := uuid.New()

		Expect(deleteMicroVM(id)).To(Succeed())

		Expect(env.Managers.CallsOf(integrationtest.MicroVMManager)).To(HaveLen(1))
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(BeEmpty())
	})

	It("keeps the microvm when the network manager refuses to remove its adapter", func() {
		id, _ := createWithNetwork()

		env.Managers.Refuse(integrationtest.NetworkManager, connect.NewError(connect.CodeInternal, errors.New("no")))

		err := deleteMicroVM(id)

		Expect(err).To(HaveOccurred())

		dbContext, dbErr := env.DBFactory.NewDbContext(ctx)
		Expect(dbErr).NotTo(HaveOccurred())

		_, findErr := dbContext.MicroVms().Find(ctx, id)
		Expect(findErr).NotTo(HaveOccurred())
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(BeEmpty())
	})

	It("keeps the microvm when the microvm manager refuses to delete it", func() {
		id, _ := createWithNetwork()

		env.Managers.Refuse(integrationtest.MicroVMManager, connect.NewError(connect.CodeInternal, errors.New("no")))

		err := deleteMicroVM(id)

		Expect(err).To(HaveOccurred())

		dbContext, dbErr := env.DBFactory.NewDbContext(ctx)
		Expect(dbErr).NotTo(HaveOccurred())

		_, findErr := dbContext.MicroVms().Find(ctx, id)
		Expect(findErr).NotTo(HaveOccurred())
		Expect(env.Managers.CallsOf(integrationtest.NetworkManager)).To(BeEmpty())
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(BeEmpty())
	})
})
