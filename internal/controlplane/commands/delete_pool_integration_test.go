//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("deleting a pool", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		var err error

		env, err = integrationtest.NewEnvironment(database)
		Expect(err).NotTo(HaveOccurred())

		ctx = context.WithoutCancel(specCtx)

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})
	})

	addPool := func(name string) *models.Pool {
		pool := models.NewPool(uuid.New(), name, models.NewLocalPoolDetails())

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Pools().Insert(pool)
		})).To(Succeed())

		return pool
	}

	deletePool := func(identifier string) error {
		_, err := commands.NewDeletePoolHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, commands.DeletePoolCommand{Identifier: identifier})

		return err
	}

	It("hands the pool to the reconciler", func() {
		pool := addPool("fast")

		Expect(deletePool("fast")).To(Succeed())

		Expect(env.Reconciler.ReconciledPools()).To(Equal([]uuid.UUID{pool.GetID()}))
	})

	It("keeps the pool and marks it as deleting for the reconciler to finish", func() {
		addPool("fast")

		Expect(deletePool("fast")).To(Succeed())

		result, err := queries.NewInspectPoolHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectPoolQuery{Identifier: "fast"})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Pool.GetStatus()).To(Equal(models.PoolStatusDeleting))
	})

	It("finds the pool by its id as well as by its name", func() {
		pool := addPool("fast")

		Expect(deletePool(pool.GetID().String())).To(Succeed())

		Expect(env.Reconciler.ReconciledPools()).To(Equal([]uuid.UUID{pool.GetID()}))
	})

	It("refuses a pool that does not exist and reconciles nothing", func() {
		addPool("fast")

		Expect(deletePool("slow")).To(MatchError(models.ErrPoolNotFound))

		Expect(env.Reconciler.ReconciledPools()).To(BeEmpty())
	})

	It("leaves the other pools alone", func() {
		addPool("fast")
		slow := addPool("slow")

		Expect(deletePool("slow")).To(Succeed())

		Expect(env.Reconciler.ReconciledPools()).To(Equal([]uuid.UUID{slow.GetID()}))
	})
})
