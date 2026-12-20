//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("listing networks", func() {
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
		result, err := queries.NewListNetworksHandler(env.DBFactory).Handle(ctx, queries.ListNetworksQuery{})
		Expect(err).NotTo(HaveOccurred())

		names := make([]string, 0, len(result.Networks))
		for _, network := range result.Networks {
			names = append(names, network.GetName())
		}

		return names
	}

	It("lists nothing when there are no networks", func() {
		Expect(list()).To(BeEmpty())
	})

	It("lists every network", func() {
		saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		saveNetwork(ctx, env, "storage", 101, "10.0.1.0/24")

		Expect(list()).To(ConsistOf("tenant", "storage"))
	})
})
