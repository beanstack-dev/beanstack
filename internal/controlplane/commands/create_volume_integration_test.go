//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("creating a volume", func() {
	var (
		env       *integrationtest.Environment
		ctx       context.Context
		nodeCount int
	)

	BeforeEach(func(specCtx SpecContext) {
		var err error

		env, err = integrationtest.NewEnvironment(database)
		Expect(err).NotTo(HaveOccurred())

		ctx = context.WithoutCancel(specCtx)
		nodeCount = 0

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})
	})

	addNode := func() uuid.UUID {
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
			8<<30,
			100<<30,
		)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Nodes().Insert(node)
		})).To(Succeed())

		return node.GetID()
	}

	addPool := func(name string, details models.PoolDetails, status models.PoolStatus) {
		pool := models.NewPool(uuid.New(), name, details)
		pool.SetStatus(status)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Pools().Insert(pool)
		})).To(Succeed())
	}

	validVolume := func(name string, pool string) commands.CreateVolumeCommand {
		return commands.CreateVolumeCommand{
			ID:        uuid.New(),
			Name:      name,
			Serial:    uuid.NewString()[:20],
			Pool:      pool,
			SizeBytes: 10 << 30,
			Content:   models.VolumeContentBlock,
		}
	}

	create := func(command commands.CreateVolumeCommand) error {
		_, err := commands.NewCreateVolumeHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, command)

		return err
	}

	volumeNamed := func(name string) (*models.Volume, error) {
		dbContext, err := env.DBFactory.NewContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		return dbContext.Volumes().First(ctx, repositories.NewVolumeFilter().WithName(name))
	}

	Describe("in a node-local pool", func() {
		BeforeEach(func() {
			addPool("fast", models.NewLocalPoolDetails(), models.PoolStatusReady)
		})

		It("stores the volume as asked, puts it on the only node and hands it to the reconciler", func() {
			nodeID := addNode()
			command := validVolume("data", "fast")
			command.Content = models.VolumeContentFilesystem

			Expect(create(command)).To(Succeed())

			volume, err := volumeNamed("data")
			Expect(err).NotTo(HaveOccurred())
			Expect(volume.GetID()).To(Equal(command.ID))
			Expect(volume.GetSerial()).To(Equal(command.Serial))
			Expect(volume.GetSizeBytes()).To(Equal(uint64(10 << 30)))
			Expect(volume.GetContent()).To(Equal(models.VolumeContentFilesystem))
			Expect(volume.GetNodeID()).To(Equal(&nodeID))
			Expect(env.Reconciler.ReconciledVolumes()).To(Equal([]uuid.UUID{command.ID}))
		})

		It("puts the volume on the node it names", func() {
			addNode()
			second := addNode()
			command := validVolume("data", "fast")
			command.Node = second.String()

			Expect(create(command)).To(Succeed())

			volume, err := volumeNamed("data")
			Expect(err).NotTo(HaveOccurred())
			Expect(volume.GetNodeID()).To(Equal(&second))
		})

		It("refuses to guess when the cluster has several nodes and none is named", func() {
			addNode()
			addNode()

			Expect(create(validVolume("data", "fast"))).To(MatchError(models.ErrNodeLocalVolumeNeedsNode))

			_, err := volumeNamed("data")
			Expect(err).To(MatchError(models.ErrVolumeNotFound))
			Expect(env.Reconciler.ReconciledVolumes()).To(BeEmpty())
		})

		It("refuses when the cluster has no node", func() {
			Expect(create(validVolume("data", "fast"))).To(MatchError(models.ErrNoNodeForNodeLocalVolume))

			_, err := volumeNamed("data")
			Expect(err).To(MatchError(models.ErrVolumeNotFound))
		})
	})

	Describe("in a shared pool", func() {
		BeforeEach(func() {
			addPool("shared", models.NewCephPoolDetails("rbd", true), models.PoolStatusReady)
		})

		It("keeps the volume off any node", func() {
			addNode()

			Expect(create(validVolume("data", "shared"))).To(Succeed())

			volume, err := volumeNamed("data")
			Expect(err).NotTo(HaveOccurred())
			Expect(volume.GetNodeID()).To(BeNil())
		})

		It("refuses a node, because only node-local pools have one", func() {
			nodeID := addNode()
			command := validVolume("data", "shared")
			command.Node = nodeID.String()

			Expect(create(command)).To(MatchError(models.ErrVolumeNodeOnlyForNodeLocalPools))

			_, err := volumeNamed("data")
			Expect(err).To(MatchError(models.ErrVolumeNotFound))
		})
	})

	It("refuses a pool that does not exist and creates nothing", func() {
		Expect(create(validVolume("data", "missing"))).To(MatchError(models.ErrPoolNotFound))

		_, err := volumeNamed("data")
		Expect(err).To(MatchError(models.ErrVolumeNotFound))
		Expect(env.Reconciler.ReconciledVolumes()).To(BeEmpty())
	})

	It("refuses a pool that is not ready yet and creates nothing", func() {
		addPool("shared", models.NewCephPoolDetails("rbd", true), models.PoolStatusPending)

		Expect(create(validVolume("data", "shared"))).To(MatchError(models.ErrPoolNotReady))

		_, err := volumeNamed("data")
		Expect(err).To(MatchError(models.ErrVolumeNotFound))
		Expect(env.Reconciler.ReconciledVolumes()).To(BeEmpty())
	})

	It("refuses a pool that is being deleted and creates nothing", func() {
		addPool("shared", models.NewCephPoolDetails("rbd", true), models.PoolStatusDeleting)

		Expect(create(validVolume("data", "shared"))).To(MatchError(models.ErrPoolNotReady))

		_, err := volumeNamed("data")
		Expect(err).To(MatchError(models.ErrVolumeNotFound))
	})

	It("refuses a second volume with the same name and keeps the first", func() {
		addPool("shared", models.NewCephPoolDetails("rbd", true), models.PoolStatusReady)

		first := validVolume("data", "shared")
		Expect(create(first)).To(Succeed())

		Expect(create(validVolume("data", "shared"))).To(MatchError(models.ErrVolumeNameTaken))

		volume, err := volumeNamed("data")
		Expect(err).NotTo(HaveOccurred())
		Expect(volume.GetID()).To(Equal(first.ID))
		Expect(env.Reconciler.ReconciledVolumes()).To(Equal([]uuid.UUID{first.ID}))
	})
})
