//go:build integration

package queries_test

import (
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("resolving a lease", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("refuses a request that does not come from the interface of an instance", func() {
		_, err := queries.NewResolveLeaseHandler(env.DBFactory).Handle(ctx, queries.ResolveLeaseQuery{InterfaceIndex: 4294967295, MACAddress: "02:00:00:00:00:01"})

		Expect(err).To(HaveOccurred())
	})

	It("refuses a mac address that is not a mac address", func() {
		_, err := queries.NewResolveLeaseHandler(env.DBFactory).Handle(ctx, queries.ResolveLeaseQuery{InterfaceIndex: 1, MACAddress: "not a mac"})

		Expect(err).To(HaveOccurred())
	})
})
