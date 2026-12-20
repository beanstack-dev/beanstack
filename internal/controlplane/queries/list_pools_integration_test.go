//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("listing pools", func() {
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
		result, err := queries.NewListPoolsHandler(env.DBFactory).Handle(ctx, queries.ListPoolsQuery{})
		Expect(err).NotTo(HaveOccurred())

		names := make([]string, 0, len(result.Pools))
		for _, pool := range result.Pools {
			names = append(names, pool.GetName())
		}

		return names
	}

	It("lists nothing when there are no pools", func() {
		Expect(list()).To(BeEmpty())
	})

	It("lists every pool", func() {
		savePool(ctx, env, "fast")
		savePool(ctx, env, "slow")

		Expect(list()).To(ConsistOf("fast", "slow"))
	})
})
