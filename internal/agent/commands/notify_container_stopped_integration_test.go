//go:build integration

package commands_test

import (
	"beanstack/api/types"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/models"
	sharedTypes "beanstack/internal/shared/types"
	"context"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("being told that a container stopped", func() {
	var (
		env    *integrationtest.Environment
		ctx    context.Context
		events chan *types.Event
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
		events = make(chan *types.Event, 1)

		env.EventFanout.Subscribe(events)
	})

	createInstance := func() uuid.UUID {
		id := uuid.New()

		_, err := commands.NewCreateContainerHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateContainerCommand{ID: id, Image: "debian"})
		Expect(err).NotTo(HaveOccurred())

		return id
	}

	stateOf := func(id uuid.UUID) sharedTypes.ContainerState {
		dbContext, err := env.DBFactory.NewDbContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		instance, err := dbContext.Containers().Find(ctx, id)
		Expect(err).NotTo(HaveOccurred())

		return instance.GetState()
	}

	start := func(id uuid.UUID) {
		_, err := commands.NewNotifyContainerStartedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyContainerStartedCommand{ID: id})
		Expect(err).NotTo(HaveOccurred())
		Eventually(events, time.Second).Should(Receive())
	}

	It("marks the container as stopped and publishes a stopped event", func() {
		id := createInstance()
		start(id)

		_, err := commands.NewNotifyContainerStoppedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyContainerStoppedCommand{ID: id, UnixTimestampMs: 1234})

		Expect(err).NotTo(HaveOccurred())
		Expect(stateOf(id)).To(Equal(sharedTypes.ContainerStateStopped))

		var event *types.Event

		Eventually(events, time.Second).Should(Receive(&event))
		Expect(event.GetUnixTimestampMs()).To(Equal(uint64(1234)))
		Expect(event.GetInstanceEvent().GetInstanceId()).To(Equal(id.String()))
		Expect(event.GetInstanceEvent().GetStoppedEvent()).NotTo(BeNil())
	})

	It("answers with an error for a container the agent has no record of", func() {
		_, err := commands.NewNotifyContainerStoppedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyContainerStoppedCommand{ID: uuid.New(), UnixTimestampMs: 1234})

		Expect(err).To(MatchError(models.ErrContainerNotFound))
	})
	It("publishes no event for a container the agent has no record of", func() {
		_, err := commands.NewNotifyContainerStoppedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyContainerStoppedCommand{ID: uuid.New(), UnixTimestampMs: 1234})

		Expect(err).To(MatchError(models.ErrContainerNotFound))
		Consistently(events, 100*time.Millisecond).ShouldNot(Receive())
	})
})
