//go:build integration

package queries_test

import (
	"beanstack/api/types"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/queries"
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("subscribing to events", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	subscribe := func() queries.SubscribeEventsResult {
		result, err := queries.NewSubscribeEventsHandler(env.EventFanout).Handle(ctx, queries.SubscribeEventsQuery{})
		Expect(err).NotTo(HaveOccurred())

		return result
	}

	It("delivers the events that are published after subscribing", func() {
		subscription := subscribe()
		DeferCleanup(subscription.Unsubscribe)

		env.EventFanout.Publish(&types.Event{EventId: "first"})

		Eventually(subscription.Events, time.Second).Should(Receive(WithTransform((*types.Event).GetEventId, Equal("first"))))
	})

	It("delivers every event to every subscriber", func() {
		first := subscribe()
		second := subscribe()

		DeferCleanup(first.Unsubscribe)
		DeferCleanup(second.Unsubscribe)

		env.EventFanout.Publish(&types.Event{EventId: "shared"})

		Eventually(first.Events, time.Second).Should(Receive(WithTransform((*types.Event).GetEventId, Equal("shared"))))
		Eventually(second.Events, time.Second).Should(Receive(WithTransform((*types.Event).GetEventId, Equal("shared"))))
	})

	It("delivers nothing after unsubscribing", func() {
		subscription := subscribe()
		subscription.Unsubscribe()

		env.EventFanout.Publish(&types.Event{EventId: "late"})

		Consistently(subscription.Events, 100*time.Millisecond).ShouldNot(Receive())
	})
})
