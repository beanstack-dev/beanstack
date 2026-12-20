//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("listing worker nodes", func() {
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

	list := func(nodePool string) []string {
		result, err := queries.NewListWorkerNodesHandler(env.DBFactory).Handle(ctx, queries.ListWorkerNodesQuery{NodePool: nodePool})
		Expect(err).NotTo(HaveOccurred())

		addresses := make([]string, 0, len(result.Nodes))
		for _, node := range result.Nodes {
			addresses = append(addresses, node.GetAddress())
		}

		return addresses
	}

	It("lists nothing when there are no nodes", func() {
		Expect(list("")).To(BeEmpty())
	})

	It("lists every node when no node pool is given", func() {
		saveNode(ctx, env, "10.255.0.1", 4548, "default")
		saveNode(ctx, env, "10.255.0.2", 4548, "gpu")

		Expect(list("")).To(ConsistOf("10.255.0.1", "10.255.0.2"))
	})

	It("lists only the nodes of the node pool that is given", func() {
		saveNode(ctx, env, "10.255.0.1", 4548, "default")
		saveNode(ctx, env, "10.255.0.2", 4548, "gpu")
		saveNode(ctx, env, "10.255.0.3", 4548, "gpu")

		Expect(list("gpu")).To(ConsistOf("10.255.0.2", "10.255.0.3"))
	})

	It("lists nothing for a node pool without nodes", func() {
		saveNode(ctx, env, "10.255.0.1", 4548, "default")

		Expect(list("gpu")).To(BeEmpty())
	})
})
