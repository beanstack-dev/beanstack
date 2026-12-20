//go:build integration

package queries_test

import (
	"beanstack/api/types"
	"beanstack/internal/controlplane/queries"
	"context"
	"time"

	"codeberg.org/gwenya/go-fanout"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("subscribing to events", func() {
	var (
		ctx          context.Context
		eventFanout  fanout.Fanout[*types.Event]
		subscription queries.SubscribeEventsResult
	)

	BeforeEach(func(specCtx SpecContext) {
		ctx = context.WithoutCancel(specCtx)
		eventFanout = fanout.New[*types.Event]()

		DeferCleanup(eventFanout.Stop)

		var err error

		subscription, err = queries.NewSubscribeEventsHandler(eventFanout).Handle(ctx, queries.SubscribeEventsQuery{})
		Expect(err).NotTo(HaveOccurred())
	})

	It("delivers the events that are published after subscribing", func() {
		eventFanout.Publish(&types.Event{EventId: "first"})
		eventFanout.Publish(&types.Event{EventId: "second"})

		Eventually(subscription.Events).Should(Receive(HaveField("EventId", "first")))
		Eventually(subscription.Events).Should(Receive(HaveField("EventId", "second")))
	})

	It("delivers each event to every subscriber", func() {
		other, err := queries.NewSubscribeEventsHandler(eventFanout).Handle(ctx, queries.SubscribeEventsQuery{})
		Expect(err).NotTo(HaveOccurred())

		eventFanout.Publish(&types.Event{EventId: "shared"})

		Eventually(subscription.Events).Should(Receive(HaveField("EventId", "shared")))
		Eventually(other.Events).Should(Receive(HaveField("EventId", "shared")))
	})

	It("stops delivering events after unsubscribing", func() {
		subscription.Unsubscribe()

		eventFanout.Publish(&types.Event{EventId: "late"})

		Consistently(subscription.Events, 200*time.Millisecond).ShouldNot(Receive())
	})
})
