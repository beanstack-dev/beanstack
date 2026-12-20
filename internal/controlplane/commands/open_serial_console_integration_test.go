//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"context"
	"errors"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("opening a serial console", func() {
	var (
		env     *integrationtest.Environment
		ctx     context.Context
		node    *models.Node
		agent   *integrationtest.Agent
		imageID uuid.UUID
		kernel  uuid.UUID
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		node, agent = saveNodeWithAgent(ctx, env, "127.0.0.1")
		imageID = saveImageNamed(ctx, env, "debian")
		kernel = saveImageNamed(ctx, env, "kernel")
	})

	open := func(identifier string) (commands.OpenSerialConsoleResult, error) {
		return commands.NewOpenSerialConsoleHandler(env.DBFactory, env.IdentifierLookup, env.TLSConfigProvider).Handle(ctx, commands.OpenSerialConsoleCommand{Identifier: identifier})
	}

	for _, kind := range instanceKinds {
		It("answers with the address of the node and the port the agent opened for a "+kind.name, func() {
			instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, kind.details(kernel))

			result, err := open("web")

			Expect(err).NotTo(HaveOccurred())
			Expect(result.Host).To(Equal("127.0.0.1"))
			Expect(result.Port).To(Equal(int32(integrationtest.ConsolePort)))
			Expect(agent.Calls()).To(ConsistOf(integrationtest.AgentCall{Operation: kind.operationPrefix + ".console", Subject: instance.GetID().String()}))
		})
	}

	It("finds the instance by its id as well as by its name", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		_, err := open(instance.GetID().String())

		Expect(err).NotTo(HaveOccurred())
	})

	It("asks the agent of the node the instance is on", func() {
		_, otherAgent := saveNodeWithAgent(ctx, env, "localhost")
		saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		_, err := open("web")

		Expect(err).NotTo(HaveOccurred())
		Expect(otherAgent.Calls()).To(BeEmpty())
	})

	It("fails when the agent refuses", func() {
		saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))
		agent.Refuse(errors.New("not running"))

		_, err := open("web")

		Expect(err).To(HaveOccurred())
	})

	It("refuses an instance that does not exist and calls no agent", func() {
		_, err := open("missing")

		Expect(err).To(MatchError(models.ErrInstanceNotFound))
		Expect(agent.Calls()).To(BeEmpty())
	})
})
