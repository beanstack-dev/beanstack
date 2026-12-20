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

var _ = Describe("deleting a vip", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)
	})

	deleteVip := func(identifier string) error {
		_, err := commands.NewDeleteVipHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, commands.DeleteVipCommand{Identifier: identifier})

		return err
	}

	listed := func() []string {
		result, err := queries.NewListVipsHandler(env.DBFactory).Handle(ctx, queries.ListVipsQuery{})
		Expect(err).NotTo(HaveOccurred())

		names := make([]string, 0, len(result.Vips))
		for _, vip := range result.Vips {
			names = append(names, *vip.IPAddress.GetName())
		}

		return names
	}

	It("removes a vip that nobody holds", func() {
		saveVip(ctx, env, "public", nil, "203.0.113.10")

		Expect(deleteVip("public")).To(Succeed())

		Expect(listed()).To(BeEmpty())
	})

	It("finds the vip by its id as well as by its name", func() {
		vip := saveVip(ctx, env, "public", nil, "203.0.113.10")

		Expect(deleteVip(vip.GetID().String())).To(Succeed())

		Expect(listed()).To(BeEmpty())
	})

	It("leaves the other vips alone", func() {
		saveVip(ctx, env, "public", nil, "203.0.113.10")
		saveVip(ctx, env, "private", nil, "203.0.113.11")

		Expect(deleteVip("public")).To(Succeed())

		Expect(listed()).To(ConsistOf("private"))
	})

	It("refuses a vip an instance is meant to hold", func() {
		network := saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)
		node := saveNode(ctx, env, "10.255.0.1")
		instance := savePlacedInstance(ctx, env, "web", node.GetID(), saveImageNamed(ctx, env, "debian"), models.NewVMDetails("", "", "", ""), network.GetID())
		networkID := network.GetID()
		vip := saveVip(ctx, env, "public", &networkID, "10.1.0.100")

		_, err := commands.NewAttachVipHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, commands.AttachVipCommand{Identifier: "public", Instance: instance.GetName()})
		Expect(err).NotTo(HaveOccurred())

		Expect(deleteVip("public")).To(MatchError(models.ErrVipAttached))

		Expect(vipByID(ctx, env, vip.GetID())).NotTo(BeNil())
		Expect(listed()).To(ConsistOf("public"))
	})

	It("refuses a vip that does not exist", func() {
		saveVip(ctx, env, "public", nil, "203.0.113.10")

		Expect(deleteVip("missing")).To(MatchError(models.ErrVipNotFound))

		Expect(listed()).To(ConsistOf("public"))
	})
})
