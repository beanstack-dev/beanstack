//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"context"
	"errors"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("deleting an instance", func() {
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

	deleteInstance := func(identifier string, force bool) error {
		_, err := commands.NewDeleteInstanceHandler(env.DBFactory, env.IdentifierLookup, env.TLSConfigProvider).Handle(ctx, commands.DeleteInstanceCommand{Identifier: identifier, Force: force})

		return err
	}

	reserveCapacityFor := func(instance *models.Instance) {
		node.SetCPUCountReserved(node.GetCPUCountReserved() + instance.GetCPUCount())
		node.SetRAMBytesReserved(node.GetRAMBytesReserved() + instance.GetRAMBytes())
		node.SetDiskBytesReserved(node.GetDiskBytesReserved() + instance.GetDiskBytes())

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Nodes().Update(node)
		})).To(Succeed())
	}

	adaptersOf := func(instanceID uuid.UUID) []*models.NetworkAdapter {
		dbContext, err := env.DBFactory.NewContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instanceID))
		Expect(err).NotTo(HaveOccurred())

		return adapters
	}

	for _, kind := range instanceKinds {
		It("asks the agent to delete a stopped "+kind.name+" and forgets it", func() {
			instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, kind.details(kernel))

			Expect(deleteInstance("web", false)).To(Succeed())

			Expect(agent.Calls()).To(ConsistOf(integrationtest.AgentCall{Operation: kind.operationPrefix + ".delete", Subject: instance.GetID().String()}))

			_, err := instanceByID(ctx, env, instance.GetID())
			Expect(err).To(MatchError(models.ErrInstanceNotFound))
		})

		It("stops a running "+kind.name+" before it deletes it when forced", func() {
			instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, kind.details(kernel))

			Expect(deleteInstance("web", true)).To(Succeed())

			Expect(agent.Calls()).To(Equal([]integrationtest.AgentCall{
				{Operation: kind.operationPrefix + ".stop", Subject: instance.GetID().String()},
				{Operation: kind.operationPrefix + ".delete", Subject: instance.GetID().String()},
			}))

			_, err := instanceByID(ctx, env, instance.GetID())
			Expect(err).To(MatchError(models.ErrInstanceNotFound))
		})
	}

	It("finds the instance by its id as well as by its name", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))

		Expect(deleteInstance(instance.GetID().String(), false)).To(Succeed())

		_, err := instanceByID(ctx, env, instance.GetID())
		Expect(err).To(MatchError(models.ErrInstanceNotFound))
	})

	It("gives the capacity of the instance back to its node", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))
		other := saveInstance(ctx, env, "db", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))

		reserveCapacityFor(instance)
		reserveCapacityFor(other)

		Expect(deleteInstance("web", false)).To(Succeed())

		stored, err := env.Node(ctx, node.GetID())
		Expect(err).NotTo(HaveOccurred())
		Expect(stored.GetCPUCountReserved()).To(Equal(other.GetCPUCount()))
		Expect(stored.GetRAMBytesReserved()).To(Equal(other.GetRAMBytes()))
		Expect(stored.GetDiskBytesReserved()).To(Equal(other.GetDiskBytes()))
	})

	It("removes the network adapters of the instance and none of the others", func() {
		network := saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""), network.GetID())
		other := saveInstance(ctx, env, "db", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""), network.GetID())

		Expect(deleteInstance("web", false)).To(Succeed())

		Expect(adaptersOf(instance.GetID())).To(BeEmpty())
		Expect(adaptersOf(other.GetID())).To(HaveLen(1))
	})

	It("refuses an instance that is meant to be running unless forced, and calls no agent", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		Expect(deleteInstance("web", false)).To(MatchError(models.ErrInstanceNotStopped))

		Expect(agent.Calls()).To(BeEmpty())

		_, err := instanceByID(ctx, env, instance.GetID())
		Expect(err).NotTo(HaveOccurred())
	})

	It("keeps the instance and its capacity when the agent refuses to delete it", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))
		reserveCapacityFor(instance)
		agent.Refuse(errors.New("busy"))

		Expect(deleteInstance("web", false)).To(HaveOccurred())

		_, err := instanceByID(ctx, env, instance.GetID())
		Expect(err).NotTo(HaveOccurred())

		stored, err := env.Node(ctx, node.GetID())
		Expect(err).NotTo(HaveOccurred())
		Expect(stored.GetCPUCountReserved()).To(Equal(instance.GetCPUCount()))
	})

	It("does not delete a forced instance that the agent failed to stop", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		agent.Refuse(errors.New("busy"))

		Expect(deleteInstance("web", true)).To(HaveOccurred())

		Expect(agent.Calls()).To(ConsistOf(HaveField("Operation", "vm.stop")))

		_, err := instanceByID(ctx, env, instance.GetID())
		Expect(err).NotTo(HaveOccurred())
	})

	It("refuses an instance that does not exist and calls no agent", func() {
		Expect(deleteInstance("missing", false)).To(MatchError(models.ErrInstanceNotFound))

		Expect(agent.Calls()).To(BeEmpty())
	})
})
