//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("listing node pools", func() {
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
		result, err := queries.NewListNodePoolsHandler(env.DBFactory).Handle(ctx, queries.ListNodePoolsQuery{})
		Expect(err).NotTo(HaveOccurred())

		return result.NodePools
	}

	It("lists nothing when there are no nodes", func() {
		Expect(list()).To(BeEmpty())
	})

	It("lists each node pool once, however many nodes it has", func() {
		saveNode(ctx, env, "10.255.0.1", 4548, "default")
		saveNode(ctx, env, "10.255.0.2", 4548, "default")
		saveNode(ctx, env, "10.255.0.3", 4548, "gpu")

		Expect(list()).To(ConsistOf("default", "gpu"))
	})
})
