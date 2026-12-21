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

var _ = Describe("stopping a vm", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("stops the vm on the qemu manager", func() {
		id := uuid.NewString()

		_, err := commands.NewStopVMHandler(env.Endpoints()).Handle(ctx, commands.StopVMCommand{ID: id})

		Expect(err).NotTo(HaveOccurred())
		Expect(env.Managers.Calls()).To(Equal([]integrationtest.ManagerCall{{Manager: integrationtest.QemuManager, Operation: "StopVM", Subject: id}}))
	})
})
