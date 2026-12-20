//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("creating a pool", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)
	})

	create := func(command commands.CreatePoolCommand) error {
		_, err := commands.NewCreatePoolHandler(env.DBFactory, env.Reconciler).Handle(ctx, command)

		return err
	}

	inspect := func(identifier string) *models.Pool {
		result, err := queries.NewInspectPoolHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectPoolQuery{Identifier: identifier})
		Expect(err).NotTo(HaveOccurred())

		return result.Pool
	}

	It("stores a local pool as a pending node-local pool and hands it to the reconciler", func() {
		command := commands.CreatePoolCommand{ID: uuid.New(), Name: "fast", Details: models.NewLocalPoolDetails()}

		result, err := commands.NewCreatePoolHandler(env.DBFactory, env.Reconciler).Handle(ctx, command)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.ID).To(Equal(command.ID))

		pool := inspect("fast")
		Expect(pool.GetID()).To(Equal(command.ID))
		Expect(pool.GetDriver()).To(Equal(models.PoolDriverLocal))
		Expect(pool.GetScope()).To(Equal(models.PoolScopeNodeLocal))
		Expect(pool.GetStatus()).To(Equal(models.PoolStatusPending))
		Expect(env.Reconciler.ReconciledPools()).To(Equal([]uuid.UUID{command.ID}))
	})

	It("stores a ceph pool as a distributed pool with its details", func() {
		command := commands.CreatePoolCommand{ID: uuid.New(), Name: "shared", Details: models.NewCephPoolDetails("rbd", true)}

		Expect(create(command)).To(Succeed())

		pool := inspect("shared")
		Expect(pool.GetDriver()).To(Equal(models.PoolDriverCeph))
		Expect(pool.GetScope()).To(Equal(models.PoolScopeDistributed))
		Expect(pool.GetDetails()).To(Equal(models.NewCephPoolDetails("rbd", true)))
	})

	It("refuses a name that is taken and reconciles nothing", func() {
		Expect(create(commands.CreatePoolCommand{ID: uuid.New(), Name: "fast", Details: models.NewLocalPoolDetails()})).To(Succeed())

		err := create(commands.CreatePoolCommand{ID: uuid.New(), Name: "fast", Details: models.NewLocalPoolDetails()})

		Expect(err).To(MatchError(models.ErrPoolNameTaken))
		Expect(env.Reconciler.ReconciledPools()).To(HaveLen(1))
	})

	It("refuses an id that is taken and reconciles nothing more", func() {
		id := uuid.New()
		Expect(create(commands.CreatePoolCommand{ID: id, Name: "fast", Details: models.NewLocalPoolDetails()})).To(Succeed())

		err := create(commands.CreatePoolCommand{ID: id, Name: "slow", Details: models.NewLocalPoolDetails()})

		Expect(err).To(MatchError(models.ErrPoolIDTaken))
		Expect(env.Reconciler.ReconciledPools()).To(HaveLen(1))
	})
})
