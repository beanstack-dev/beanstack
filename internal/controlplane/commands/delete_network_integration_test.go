//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("deleting a network", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)
	})

	deleteNetwork := func(identifier string) error {
		_, err := commands.NewDeleteNetworkHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, commands.DeleteNetworkCommand{Identifier: identifier})

		return err
	}

	listed := func() []string {
		result, err := queries.NewListNetworksHandler(env.DBFactory).Handle(ctx, queries.ListNetworksQuery{})
		Expect(err).NotTo(HaveOccurred())

		names := make([]string, 0, len(result.Networks))
		for _, network := range result.Networks {
			names = append(names, network.GetName())
		}

		return names
	}

	It("removes the network", func() {
		saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)

		Expect(deleteNetwork("tenant")).To(Succeed())

		Expect(listed()).To(BeEmpty())
	})

	It("finds the network by its id as well as by its name", func() {
		network := saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)

		Expect(deleteNetwork(network.GetID().String())).To(Succeed())

		Expect(listed()).To(BeEmpty())
	})

	It("leaves the other networks alone", func() {
		saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)
		saveNetwork(ctx, env, "storage", 101, "10.2.0.0/24", models.IpamModeAuto)

		Expect(deleteNetwork("tenant")).To(Succeed())

		Expect(listed()).To(ConsistOf("storage"))
	})

	It("refuses a network that an instance is on", func() {
		network := saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)
		saveInstance(ctx, env, "web", saveNode(ctx, env, "10.255.0.1").GetID(), saveImageNamed(ctx, env, "debian"), models.InstanceStateRunning, models.NewVMDetails("", "", "", ""), network.GetID())

		Expect(deleteNetwork("tenant")).To(MatchError(models.ErrNetworkInUse))

		Expect(listed()).To(ConsistOf("tenant"))
	})

	It("refuses a network that does not exist", func() {
		saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)

		Expect(deleteNetwork("missing")).To(MatchError(models.ErrNetworkNotFound))

		Expect(listed()).To(ConsistOf("tenant"))
	})
})
