//go:build integration

package commands_test

import (
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/services"
	"context"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("being told that a terminal server started", func() {
	var env *integrationtest.Environment

	BeforeEach(func() {
		env = newEnvironment()
	})

	It("tells whoever waits for the terminal of the instance which port to use", func() {
		id := uuid.New()
		waiting := env.TerminalService.WaitForTerminalReady(id)

		_, err := commands.NewNotifyTerminalServerStartedHandler(env.TerminalService).Handle(context.Background(), commands.NotifyTerminalServerStartedCommand{InstanceID: id, Port: 7005})

		Expect(err).NotTo(HaveOccurred())
		Eventually(waiting, time.Second).Should(Receive(Equal(services.WaitForTerminalReadyResponse{Port: 7005})))
	})

	It("does not tell the terminal of another instance", func() {
		waiting := env.TerminalService.WaitForTerminalReady(uuid.New())

		_, err := commands.NewNotifyTerminalServerStartedHandler(env.TerminalService).Handle(context.Background(), commands.NotifyTerminalServerStartedCommand{InstanceID: uuid.New(), Port: 7005})

		Expect(err).NotTo(HaveOccurred())
		Consistently(waiting, 100*time.Millisecond).ShouldNot(Receive())
	})
})
