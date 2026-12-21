//go:build integration

package commands_test

import (
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/models"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("starting a vm", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("starts the vm on the qemu manager", func() {
		id := uuid.NewString()

		_, err := commands.NewStartVMHandler(env.Endpoints()).Handle(ctx, commands.StartVMCommand{ID: id})

		Expect(err).NotTo(HaveOccurred())
		Expect(env.Managers.Calls()).To(Equal([]integrationtest.ManagerCall{{Manager: integrationtest.QemuManager, Operation: "StartVM", Subject: id}}))
	})

	It("answers that the manager is unavailable when it is not running", func() {
		env.Managers.Stop()

		_, err := commands.NewStartVMHandler(env.Endpoints()).Handle(ctx, commands.StartVMCommand{ID: uuid.NewString()})

		Expect(err).To(MatchError(models.ErrManagerUnavailable))
	})
})
