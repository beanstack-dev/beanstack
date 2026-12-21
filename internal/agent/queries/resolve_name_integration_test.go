//go:build integration

package queries_test

import (
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/queries"
	"beanstack/internal/shared/node"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("resolving a name", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("refuses a request that does not come from the interface of an instance", func() {
		_, err := queries.NewResolveNameHandler(env.DBFactory, node.Config{ControlPlaneAddress: "127.0.0.1:1"}, nil).Handle(ctx, queries.ResolveNameQuery{InterfaceIndex: 4294967295, InstanceName: "web"})

		Expect(err).To(HaveOccurred())
	})
})
