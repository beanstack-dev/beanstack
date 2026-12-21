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

var _ = Describe("being told that a microvm restarted", func() {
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

		_, err := commands.NewCreateMicroVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateMicroVMCommand{ID: id, Image: "debian"})
		Expect(err).NotTo(HaveOccurred())

		return id
	}

	stateOf := func(id uuid.UUID) sharedTypes.MicroVMState {
		dbContext, err := env.DBFactory.NewDbContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		instance, err := dbContext.MicroVms().Find(ctx, id)
		Expect(err).NotTo(HaveOccurred())

		return instance.GetState()
	}

	It("marks the microvm as running and publishes a restarted event that says who restarted it", func() {
		id := createInstance()

		_, err := commands.NewNotifyMicroVMRestartedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyMicroVMRestartedCommand{ID: id, UnixTimestampMs: 1234, GuestInitiated: true})

		Expect(err).NotTo(HaveOccurred())
		Expect(stateOf(id)).To(Equal(sharedTypes.MicroVMStateRunning))

		var event *types.Event

		Eventually(events, time.Second).Should(Receive(&event))
		Expect(event.GetUnixTimestampMs()).To(Equal(uint64(1234)))
		Expect(event.GetInstanceEvent().GetInstanceId()).To(Equal(id.String()))
		Expect(event.GetInstanceEvent().GetRestartedEvent().GetGuestInitiated()).To(BeTrue())
	})

	It("answers with an error for a microvm the agent has no record of", func() {
		_, err := commands.NewNotifyMicroVMRestartedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyMicroVMRestartedCommand{ID: uuid.New(), UnixTimestampMs: 1234})

		Expect(err).To(MatchError(models.ErrMicroVMNotFound))
	})
	It("publishes no event for a microvm the agent has no record of", func() {
		_, err := commands.NewNotifyMicroVMRestartedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyMicroVMRestartedCommand{ID: uuid.New(), UnixTimestampMs: 1234})

		Expect(err).To(MatchError(models.ErrMicroVMNotFound))
		Consistently(events, 100*time.Millisecond).ShouldNot(Receive())
	})
})
