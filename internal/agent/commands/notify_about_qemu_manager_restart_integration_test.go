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

var _ = Describe("being told that the qemu manager restarted", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	createVM := func() uuid.UUID {
		id := uuid.New()

		_, err := commands.NewCreateVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateVMCommand{ID: id, Image: "debian"})
		Expect(err).NotTo(HaveOccurred())

		return id
	}

	notify := func(knownVMIDs ...uuid.UUID) error {
		_, err := commands.NewNotifyAboutQemuManagerRestartHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.NotifyAboutQemuManagerRestartCommand{KnownVMIDs: knownVMIDs})

		return err
	}

	It("has the reconciler modify the vms the manager knows and create the ones it lost", func() {
		known := createVM()
		lost := createVM()
		createdBefore := env.Reconciler.CreatedVMs()

		Expect(notify(known)).To(Succeed())

		Expect(env.Reconciler.ModifiedVMs()).To(Equal([]uuid.UUID{known}))
		Expect(env.Reconciler.CreatedVMs()[len(createdBefore):]).To(Equal([]integrationtest.InstanceCreation{{ID: lost, StartImmediately: false}}))
	})

	It("ignores a vm the manager knows and the agent has no record of", func() {
		Expect(notify(uuid.New())).To(Succeed())

		Expect(env.Reconciler.ModifiedVMs()).To(BeEmpty())
		Expect(env.Reconciler.CreatedVMs()).To(BeEmpty())
	})
})
