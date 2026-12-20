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

var _ = Describe("restarting an instance", func() {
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

	restart := func(identifier string) error {
		_, err := commands.NewRestartInstanceHandler(env.DBFactory, env.IdentifierLookup, env.TLSConfigProvider).Handle(ctx, commands.RestartInstanceCommand{Identifier: identifier})

		return err
	}

	for _, kind := range instanceKinds {
		It("asks the agent to restart a "+kind.name, func() {
			instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, kind.details(kernel))

			Expect(restart("web")).To(Succeed())

			Expect(agent.Calls()).To(ConsistOf(integrationtest.AgentCall{Operation: kind.operationPrefix + ".restart", Subject: instance.GetID().String()}))
		})
	}

	It("finds the instance by its id as well as by its name", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		Expect(restart(instance.GetID().String())).To(Succeed())

		Expect(agent.Calls()).To(HaveLen(1))
	})

	It("does not change what the instance is meant to be doing", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		Expect(restart("web")).To(Succeed())

		stored, err := instanceByID(ctx, env, instance.GetID())
		Expect(err).NotTo(HaveOccurred())
		Expect(stored.GetDesiredState()).To(Equal(models.InstanceStateRunning))
	})

	It("leaves the agents of the other nodes alone", func() {
		_, otherAgent := saveNodeWithAgent(ctx, env, "localhost")
		saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		Expect(restart("web")).To(Succeed())

		Expect(otherAgent.Calls()).To(BeEmpty())
	})

	It("fails when the agent refuses", func() {
		saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))
		agent.Refuse(errors.New("not running"))

		Expect(restart("web")).To(HaveOccurred())
	})

	It("refuses an instance that does not exist and calls no agent", func() {
		Expect(restart("missing")).To(MatchError(models.ErrInstanceNotFound))

		Expect(agent.Calls()).To(BeEmpty())
	})
})
