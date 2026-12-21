//go:build integration

package commands_test

import (
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("being told that the container manager restarted", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("has the reconciler create every container without starting it", func() {
		first := uuid.New()
		second := uuid.New()

		for _, id := range []uuid.UUID{first, second} {
			_, err := commands.NewCreateContainerHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateContainerCommand{ID: id, Image: "debian"})
			Expect(err).NotTo(HaveOccurred())
		}

		createdBefore := env.Reconciler.CreatedContainers()

		_, err := commands.NewNotifyAboutContainerManagerRestartHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.NotifyAboutContainerManagerRestartCommand{})

		Expect(err).NotTo(HaveOccurred())
		Expect(env.Reconciler.CreatedContainers()[len(createdBefore):]).To(ConsistOf(
			integrationtest.InstanceCreation{ID: first, StartImmediately: false},
			integrationtest.InstanceCreation{ID: second, StartImmediately: false},
		))
	})

	It("has the reconciler create nothing when there is no container", func() {
		_, err := commands.NewNotifyAboutContainerManagerRestartHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.NotifyAboutContainerManagerRestartCommand{})

		Expect(err).NotTo(HaveOccurred())
		Expect(env.Reconciler.CreatedContainers()).To(BeEmpty())
	})
})
