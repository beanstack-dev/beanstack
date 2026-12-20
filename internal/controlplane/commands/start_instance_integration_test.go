//go:build integration

package commands_test

import (
	"beanstack/api/types"
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("starting an instance", func() {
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

	start := func(identifier string) error {
		_, err := commands.NewStartInstanceHandler(env.DBFactory, env.IdentifierLookup, env.TLSConfigProvider).Handle(ctx, commands.StartInstanceCommand{Identifier: identifier})

		return err
	}

	for _, kind := range instanceKinds {
		It("asks the agent to start a stopped "+kind.name+" and wants it running", func() {
			instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, kind.details(kernel))

			Expect(start("web")).To(Succeed())

			Expect(agent.Calls()).To(ConsistOf(HaveField("Operation", kind.operationPrefix+".start")))
			Expect(agent.Calls()[0].Subject).To(Equal(instance.GetID().String()))

			stored, err := instanceByID(ctx, env, instance.GetID())
			Expect(err).NotTo(HaveOccurred())
			Expect(stored.GetDesiredState()).To(Equal(models.InstanceStateRunning))
		})
	}

	It("finds the instance by its id as well as by its name", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))

		Expect(start(instance.GetID().String())).To(Succeed())

		Expect(agent.Calls()).To(HaveLen(1))
	})

	It("sends the volumes that are attached to the instance", func() {
		pool := savePool(ctx, env, "fast", models.NewLocalPoolDetails())
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))
		attached := saveVolume(ctx, env, "data", pool.GetID(), pointer.To(node.GetID()), models.VolumeContentBlock)
		saveVolume(ctx, env, "unused", pool.GetID(), nil, models.VolumeContentBlock)

		attached.SetAttachedInstanceID(pointer.To(instance.GetID()))
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Volumes().Update(attached)
		})).To(Succeed())

		Expect(start("web")).To(Succeed())

		volumes := agent.Calls()[0].Volumes
		Expect(volumes).To(HaveLen(1))
		Expect(volumes[0].GetVolumeId()).To(Equal(attached.GetID().String()))
		Expect(volumes[0].GetPoolId()).To(Equal(pool.GetID().String()))
		Expect(volumes[0].GetSerial()).To(Equal(attached.GetSerial()))
		Expect(volumes[0].GetContent()).To(Equal(types.VolumeContent_VOLUME_CONTENT_BLOCK))
		Expect(volumes[0].GetLocal()).NotTo(BeNil())
	})

	It("sends the destination of a filesystem volume", func() {
		pool := savePool(ctx, env, "fast", models.NewLocalPoolDetails())
		instance := saveInstance(ctx, env, "box", node.GetID(), imageID, models.InstanceStateStopped, models.NewContainerDetails(nil))
		attached := saveVolume(ctx, env, "files", pool.GetID(), pointer.To(node.GetID()), models.VolumeContentFilesystem)

		attached.SetAttachedInstanceID(pointer.To(instance.GetID()))
		attached.SetDestination(pointer.To("/data"))
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Volumes().Update(attached)
		})).To(Succeed())

		Expect(start("box")).To(Succeed())

		Expect(agent.Calls()[0].Volumes[0].GetDestination()).To(Equal("/data"))
	})

	It("refuses a volume of a ceph pool and does not call the agent", func() {
		pool := savePool(ctx, env, "shared", models.NewCephPoolDetails("rbd", true))
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))
		attached := saveVolume(ctx, env, "data", pool.GetID(), nil, models.VolumeContentBlock)

		attached.SetAttachedInstanceID(pointer.To(instance.GetID()))
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Volumes().Update(attached)
		})).To(Succeed())

		Expect(start("web")).To(MatchError(models.ErrCephVolumeDriverUnimplemented))

		Expect(agent.Calls()).To(BeEmpty())
	})

	It("leaves the agents of the other nodes alone", func() {
		_, otherAgent := saveNodeWithAgent(ctx, env, "localhost")
		saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))

		Expect(start("web")).To(Succeed())

		Expect(otherAgent.Calls()).To(BeEmpty())
	})

	It("wants the instance running even when the agent refuses, so that the reconciler can retry", func() {
		instance := saveInstance(ctx, env, "web", node.GetID(), imageID, models.InstanceStateStopped, models.NewVMDetails("", "", "", ""))

		agent.Refuse(errors.New("no capacity"))

		Expect(start("web")).To(HaveOccurred())

		stored, err := instanceByID(ctx, env, instance.GetID())
		Expect(err).NotTo(HaveOccurred())
		Expect(stored.GetDesiredState()).To(Equal(models.InstanceStateRunning))
	})

	It("refuses an instance that does not exist and calls no agent", func() {
		Expect(start("missing")).To(MatchError(models.ErrInstanceNotFound))

		Expect(agent.Calls()).To(BeEmpty())
	})
})
