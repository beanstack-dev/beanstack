//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("inspecting a pool", func() {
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

	addPool := func(name string, details models.PoolDetails) *models.Pool {
		pool := models.NewPool(uuid.New(), name, details)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Pools().Insert(pool)
		})).To(Succeed())

		return pool
	}

	inspect := func(identifier string) (queries.InspectPoolResult, error) {
		return queries.NewInspectPoolHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.InspectPoolQuery{Identifier: identifier})
	}

	It("finds a pool by its name", func() {
		pool := addPool("fast", models.NewLocalPoolDetails())

		result, err := inspect("fast")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Pool.GetID()).To(Equal(pool.GetID()))
		Expect(result.Pool.GetName()).To(Equal("fast"))
	})

	It("finds a pool by its id", func() {
		pool := addPool("fast", models.NewLocalPoolDetails())

		result, err := inspect(pool.GetID().String())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Pool.GetName()).To(Equal("fast"))
	})

	It("returns the details the pool was created with", func() {
		addPool("shared", models.NewCephPoolDetails("rbd", true))

		result, err := inspect("shared")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Pool.GetDriver()).To(Equal(models.PoolDriverCeph))
		Expect(result.Pool.GetDetails()).To(Equal(models.NewCephPoolDetails("rbd", true)))
	})

	It("tells pools of the same kind apart by name", func() {
		addPool("one", models.NewLocalPoolDetails())
		two := addPool("two", models.NewLocalPoolDetails())

		result, err := inspect("two")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Pool.GetID()).To(Equal(two.GetID()))
	})

	It("refuses a name no pool has", func() {
		addPool("fast", models.NewLocalPoolDetails())

		_, err := inspect("slow")

		Expect(err).To(MatchError(models.ErrPoolNotFound))
	})

	It("refuses an id no pool has", func() {
		_, err := inspect(uuid.NewString())

		Expect(err).To(MatchError(models.ErrPoolNotFound))
	})
})
