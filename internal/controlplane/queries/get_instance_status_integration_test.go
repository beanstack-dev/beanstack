//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("getting the status of an instance", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})
	})

	status := func(identifier string) (queries.GetInstanceStatusResult, error) {
		return queries.NewGetInstanceStatusHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, queries.GetInstanceStatusQuery{Identifier: identifier})
	}

	It("returns the desired and the current state of the instance", func() {
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := saveImage(ctx, env, "debian")
		saved := saveInstance(ctx, env, "web", node.GetID(), image.GetID())

		saved.Instance.SetCurrentState(models.InstanceStateStopped)
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Instances().Update(saved.Instance)
		})).To(Succeed())

		result, err := status("web")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Instance.GetDesiredState()).To(Equal(models.InstanceStateRunning))
		Expect(result.Instance.GetCurrentState()).To(Equal(models.InstanceStateStopped))
	})

	It("finds the instance by its id as well as by its name", func() {
		node := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		image := saveImage(ctx, env, "debian")
		saved := saveInstance(ctx, env, "web", node.GetID(), image.GetID())

		result, err := status(saved.Instance.GetID().String())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Instance.GetName()).To(Equal("web"))
	})

	It("refuses an instance that does not exist", func() {
		_, err := status("missing")

		Expect(err).To(MatchError(models.ErrInstanceNotFound))
	})
})
