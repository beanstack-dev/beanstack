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

var _ = Describe("being told that the microvm manager restarted", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("has the reconciler create every microvm without starting it", func() {
		first := uuid.New()
		second := uuid.New()

		for _, id := range []uuid.UUID{first, second} {
			_, err := commands.NewCreateMicroVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateMicroVMCommand{ID: id, Image: "debian"})
			Expect(err).NotTo(HaveOccurred())
		}

		createdBefore := env.Reconciler.CreatedMicroVMs()

		_, err := commands.NewNotifyAboutMicroVMManagerRestartHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.NotifyAboutMicroVMManagerRestartCommand{})

		Expect(err).NotTo(HaveOccurred())
		Expect(env.Reconciler.CreatedMicroVMs()[len(createdBefore):]).To(ConsistOf(
			integrationtest.InstanceCreation{ID: first, StartImmediately: false},
			integrationtest.InstanceCreation{ID: second, StartImmediately: false},
		))
	})

	It("has the reconciler create nothing when there is no microvm", func() {
		_, err := commands.NewNotifyAboutMicroVMManagerRestartHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.NotifyAboutMicroVMManagerRestartCommand{})

		Expect(err).NotTo(HaveOccurred())
		Expect(env.Reconciler.CreatedMicroVMs()).To(BeEmpty())
	})
})
