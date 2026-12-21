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

var _ = Describe("being told that a vm stopped", func() {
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

		_, err := commands.NewCreateVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateVMCommand{ID: id, Image: "debian"})
		Expect(err).NotTo(HaveOccurred())

		return id
	}

	stateOf := func(id uuid.UUID) sharedTypes.VMState {
		dbContext, err := env.DBFactory.NewDbContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		instance, err := dbContext.Vms().Find(ctx, id)
		Expect(err).NotTo(HaveOccurred())

		return instance.GetState()
	}

	start := func(id uuid.UUID) {
		_, err := commands.NewNotifyVMStartedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyVMStartedCommand{ID: id})
		Expect(err).NotTo(HaveOccurred())
		Eventually(events, time.Second).Should(Receive())
	}

	It("marks the vm as stopped and publishes a stopped event that says who stopped it", func() {
		id := createInstance()
		start(id)

		_, err := commands.NewNotifyVMStoppedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyVMStoppedCommand{ID: id, UnixTimestampMs: 1234, GuestInitiated: true})

		Expect(err).NotTo(HaveOccurred())
		Expect(stateOf(id)).To(Equal(sharedTypes.VMStateStopped))

		var event *types.Event

		Eventually(events, time.Second).Should(Receive(&event))
		Expect(event.GetUnixTimestampMs()).To(Equal(uint64(1234)))
		Expect(event.GetInstanceEvent().GetInstanceId()).To(Equal(id.String()))
		Expect(event.GetInstanceEvent().GetStoppedEvent().GetGuestInitiated()).To(BeTrue())
	})

	It("answers with an error for a vm the agent has no record of", func() {
		_, err := commands.NewNotifyVMStoppedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyVMStoppedCommand{ID: uuid.New(), UnixTimestampMs: 1234})

		Expect(err).To(MatchError(models.ErrVMNotFound))
	})
	It("publishes no event for a vm the agent has no record of", func() {
		_, err := commands.NewNotifyVMStoppedHandler(env.DBFactory, env.EventFanout).Handle(ctx, commands.NotifyVMStoppedCommand{ID: uuid.New(), UnixTimestampMs: 1234})

		Expect(err).To(MatchError(models.ErrVMNotFound))
		Consistently(events, 100*time.Millisecond).ShouldNot(Receive())
	})
})
