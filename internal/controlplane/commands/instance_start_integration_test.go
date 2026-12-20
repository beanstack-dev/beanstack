//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("starting an instance", func() {
	var (
		env       *integrationtest.Environment
		ctx       context.Context
		imageName string
		nodeCount int
	)

	BeforeEach(func(specCtx SpecContext) {
		var err error

		env, err = integrationtest.NewEnvironment(database, GinkgoT().TempDir())
		Expect(err).NotTo(HaveOccurred())

		ctx = env.Context(context.WithoutCancel(specCtx))
		nodeCount = 0

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(env.Close()).To(Succeed())
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})

		imageName = createImage(ctx, env, "debian")
	})

	addNodeWithAgent := func() (uuid.UUID, *integrationtest.Agent) {
		nodeCount++

		node := models.NewNode(
			uuid.NewString(),
			[]byte(uuid.NewString()),
			fmt.Sprintf("10.255.0.%d", nodeCount),
			4547,
			4548,
			"default",
			"x86_64",
			4,
			8*gib,
			100*gib,
		)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Nodes().Insert(node)
		})).To(Succeed())

		agent, err := env.StartAgent(node.GetID())
		Expect(err).NotTo(HaveOccurred())

		return node.GetID(), agent
	}

	createStoppedInstance := func(name string) uuid.UUID {
		command := commands.CreateInstanceCommand{
			ID:           uuid.New(),
			Name:         name,
			Image:        imageName,
			Arch:         "x86_64",
			CPUCount:     1,
			RAMBytes:     baselineRAM,
			DiskBytes:    baselineDisk,
			DesiredState: models.InstanceStateStopped,
			Details:      commands.VMDetails{},
		}

		_, err := commands.HandleCreateInstance(ctx, command)
		Expect(err).NotTo(HaveOccurred())

		return command.ID
	}

	inspectInstance := func(name string) *models.Instance {
		result, err := queries.HandleInspectInstance(ctx, queries.InspectInstanceQuery{Identifier: name})
		Expect(err).NotTo(HaveOccurred())

		return result.Instance
	}

	start := func(name string) error {
		_, err := commands.HandleStartInstance(ctx, commands.StartInstanceCommand{Identifier: name})

		return err
	}

	It("asks the agent of the instance's node to start the virtual machine", func() {
		_, agent := addNodeWithAgent()
		instanceID := createStoppedInstance("web")

		Expect(start("web")).To(Succeed())

		Expect(agent.Started()).To(ConsistOf(integrationtest.StartedInstance{
			Kind:       models.InstanceKindVM,
			InstanceID: instanceID,
		}))
	})

	It("sets the desired state to running", func() {
		addNodeWithAgent()

		createStoppedInstance("web")

		Expect(start("web")).To(Succeed())

		Expect(inspectInstance("web").GetDesiredState()).To(Equal(models.InstanceStateRunning))
	})

	It("leaves the agents of other nodes alone", func() {
		_, firstAgent := addNodeWithAgent()
		_, secondAgent := addNodeWithAgent()

		createStoppedInstance("web")

		Expect(start("web")).To(Succeed())

		Expect(len(firstAgent.Started()) + len(secondAgent.Started())).To(Equal(1))
	})

	It("refuses an instance that does not exist", func() {
		_, agent := addNodeWithAgent()

		err := start("missing")

		Expect(err).To(MatchError(models.ErrInstanceNotFound))
		Expect(agent.Started()).To(BeEmpty())
	})

	It("keeps the desired state running when the agent refuses, so the reconciler can retry", func() {
		_, agent := addNodeWithAgent()

		createStoppedInstance("web")

		agent.RefuseToStart(errors.New("disk is gone"))

		err := start("web")

		Expect(err).To(MatchError(ContainSubstring("calling agent to start instance")))
		Expect(inspectInstance("web").GetDesiredState()).To(Equal(models.InstanceStateRunning))
	})
})
