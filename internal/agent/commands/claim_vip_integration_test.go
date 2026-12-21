//go:build integration

package commands_test

import (
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/shared/node"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("claiming a vip", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("refuses a claim that does not come from the interface of an instance", func() {
		handler := commands.NewClaimVipHandler(env.DBFactory, node.Config{ControlPlaneAddress: "127.0.0.1:1"}, nil)

		_, err := handler.Handle(ctx, commands.ClaimVipCommand{InterfaceIndex: 4294967295, SerialNumber: "serial", Identifier: "public"})

		Expect(err).To(MatchError(commands.ErrInstanceIdentityNotVerified))
	})
})
