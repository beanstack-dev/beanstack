//go:build integration

package queries_test

import (
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("resolving the instance behind an interface", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("refuses a request that does not come from the interface of an instance", func() {
		_, err := queries.NewResolveInstanceHandler(env.DBFactory).Handle(ctx, queries.ResolveInstanceQuery{InterfaceIndex: 4294967295, SerialNumber: "serial"})

		Expect(err).To(HaveOccurred())
	})
})
