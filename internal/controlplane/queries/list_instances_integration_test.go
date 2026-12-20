//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("listing instances", func() {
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

	list := func() []string {
		result, err := queries.NewListInstancesHandler(env.DBFactory).Handle(ctx, queries.ListInstancesQuery{})
		Expect(err).NotTo(HaveOccurred())

		names := make([]string, 0, len(result.Instances))
		for _, instance := range result.Instances {
			names = append(names, instance.GetName())
		}

		return names
	}

	It("lists nothing when there are no instances", func() {
		Expect(list()).To(BeEmpty())
	})

	It("lists every instance, on every node", func() {
		first := saveNode(ctx, env, "10.255.0.1", 4548, "default")
		second := saveNode(ctx, env, "10.255.0.2", 4548, "default")
		image := saveImage(ctx, env, "debian")
		saveInstance(ctx, env, "web", first.GetID(), image.GetID())
		saveInstance(ctx, env, "db", second.GetID(), image.GetID())

		Expect(list()).To(ConsistOf("web", "db"))
	})
})
