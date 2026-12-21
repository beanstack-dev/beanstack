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

var _ = Describe("deleting a container", func() {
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

		_, err := commands.NewCreateContainerHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateContainerCommand{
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

	deleteContainer := func(id uuid.UUID) error {
		_, err := commands.NewDeleteContainerHandler(env.DBFactory, env.Reconciler, env.EventFanout, env.Clock, env.Endpoints()).Handle(ctx, commands.DeleteContainerCommand{ID: id.String()})

		return err
	}

	It("removes the container and its adapters, hands its networks to the reconciler and publishes an event", func() {
		id, networkID := createWithNetwork()
		events := make(chan *types.Event, 1)
		env.EventFanout.Subscribe(events)

		Expect(deleteContainer(id)).To(Succeed())

		dbContext, err := env.DBFactory.NewDbContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		_, err = dbContext.Containers().Find(ctx, id)
		Expect(err).To(MatchError(models.ErrContainerNotFound))

		adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithContainerID(id))
		Expect(err).NotTo(HaveOccurred())
		Expect(adapters).To(BeEmpty())

		Expect(env.Managers.CallsOf(integrationtest.ContainerManager)).To(HaveLen(1))
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(Equal([][]uuid.UUID{{networkID}}))

		Eventually(events, time.Second).Should(Receive(WithTransform(func(event *types.Event) string {
			return event.GetInstanceEvent().GetInstanceId()
		}, Equal(id.String()))))
	})

	It("is satisfied by a container the agent has no record of", func() {
		id := uuid.New()

		Expect(deleteContainer(id)).To(Succeed())

		Expect(env.Managers.CallsOf(integrationtest.ContainerManager)).To(HaveLen(1))
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(BeEmpty())
	})

	It("keeps the container when the network manager refuses to detach its adapters", func() {
		id, _ := createWithNetwork()

		env.Managers.Refuse(integrationtest.NetworkManager, connect.NewError(connect.CodeInternal, errors.New("no")))

		err := deleteContainer(id)

		Expect(err).To(HaveOccurred())

		dbContext, dbErr := env.DBFactory.NewDbContext(ctx)
		Expect(dbErr).NotTo(HaveOccurred())

		_, findErr := dbContext.Containers().Find(ctx, id)
		Expect(findErr).NotTo(HaveOccurred())
		Expect(env.Managers.CallsOf(integrationtest.ContainerManager)).To(BeEmpty())
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(BeEmpty())
	})

	It("keeps the container when the container manager refuses to delete it", func() {
		id, _ := createWithNetwork()

		env.Managers.Refuse(integrationtest.ContainerManager, connect.NewError(connect.CodeInternal, errors.New("no")))

		err := deleteContainer(id)

		Expect(err).To(HaveOccurred())

		dbContext, dbErr := env.DBFactory.NewDbContext(ctx)
		Expect(dbErr).NotTo(HaveOccurred())

		_, findErr := dbContext.Containers().Find(ctx, id)
		Expect(findErr).NotTo(HaveOccurred())
		Expect(env.Reconciler.RemovedUnusedNetworks()).To(BeEmpty())
	})
})
