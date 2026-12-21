//go:build integration

package queries_test

import (
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("listing the routers for ipv6", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("answers with no router on a node without adapters", func() {
		result, err := queries.NewListRouters6Handler(env.DBFactory).Handle(ctx, queries.ListRouters6Query{})

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Routers).To(BeEmpty())
	})
})
