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

var _ = Describe("stopping an instance", func() {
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

	stop := func(identifier string) error {
		_, err := commands.NewStopInstanceHandler(env.DBFactory, env.IdentifierLookup, env.TLSConfigProvider).Handle(ctx, commands.StopInstanceCommand{Identifier: identifier})

		return err
	}

	desiredStateOf := func(instanceID uuid.UUID) models.InstanceState {
		stored, err := instanceByID(ctx, env, instanceID)
		Expect(err).NotTo(HaveOccurred())

		return stored.GetDesiredState()
	}

	for _, kind := range instanceKinds {
		It("asks the agent to stop a "+kind.name+" and wants it stopped", func() {
			instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, kind.details(kernel))

			Expect(stop("web")).To(Succeed())

			Expect(agent.Calls()).To(ConsistOf(integrationtest.AgentCall{Operation: kind.operationPrefix + ".stop", Subject: instance.GetID().String()}))
			Expect(desiredStateOf(instance.GetID())).To(Equal(models.InstanceStateStopped))
		})
	}

	It("finds the instance by its id as well as by its name", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		Expect(stop(instance.GetID().String())).To(Succeed())

		Expect(agent.Calls()).To(HaveLen(1))
	})

	It("leaves the agents of the other nodes and the other instances alone", func() {
		_, otherAgent := saveNodeWithAgent(ctx, env, "localhost")
		saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))
		other := saveInstance(ctx, env, "db", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		Expect(stop("web")).To(Succeed())

		Expect(otherAgent.Calls()).To(BeEmpty())
		Expect(desiredStateOf(other.GetID())).To(Equal(models.InstanceStateRunning))
	})

	It("wants the instance stopped even when the agent refuses, so that the reconciler can retry", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		agent.Refuse(errors.New("busy"))

		Expect(stop("web")).To(HaveOccurred())

		Expect(desiredStateOf(instance.GetID())).To(Equal(models.InstanceStateStopped))
	})

	It("refuses an instance that does not exist and calls no agent", func() {
		Expect(stop("missing")).To(MatchError(models.ErrInstanceNotFound))

		Expect(agent.Calls()).To(BeEmpty())
	})
})
