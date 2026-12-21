//go:build integration

package queries_test

import (
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("resolving a router for ipv6", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("refuses a request that does not come from the interface of an instance", func() {
		_, err := queries.NewResolveRouter6Handler(env.DBFactory).Handle(ctx, queries.ResolveRouter6Query{InterfaceIndex: 4294967295, MACAddress: "02:00:00:00:00:01"})

		Expect(err).To(HaveOccurred())
	})
})
