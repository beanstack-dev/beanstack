//go:build integration

package commands_test

import (
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/models"
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("opening the serial console of a container", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	open := func(id uuid.UUID) (commands.OpenContainerSerialConsoleResult, error) {
		return commands.NewOpenContainerSerialConsoleHandler(env.TerminalService, env.Endpoints()).Handle(ctx, commands.OpenContainerSerialConsoleCommand{InstanceID: id})
	}

	It("starts the terminal server and answers with the port it reports", func() {
		id := uuid.New()

		result, err := open(id)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Port).To(Equal(integrationtest.ConsolePort))
		Expect(env.Managers.Calls()).To(Equal([]integrationtest.ManagerCall{{Manager: integrationtest.ContainerManager, Operation: "StartTerminalServer", Subject: id.String()}}))
	})

	It("passes on the refusal of the container manager", func() {
		env.Managers.Refuse(integrationtest.ContainerManager, connect.NewError(connect.CodeInternal, errors.New("no")))

		_, err := open(uuid.New())

		Expect(err).To(HaveOccurred())
	})

	It("answers that the manager is unavailable when it is not running", func() {
		env.Managers.Stop()

		_, err := open(uuid.New())

		Expect(err).To(MatchError(models.ErrManagerUnavailable))
	})
})
