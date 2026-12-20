//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("detaching a vip", func() {
	var (
		env     *integrationtest.Environment
		ctx     context.Context
		network *models.Network
		nodeID  uuid.UUID
		imageID uuid.UUID
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		network = saveNetwork(ctx, env, "tenant", 100, "10.1.0.0/24", models.IpamModeAuto)
		nodeID = saveNode(ctx, env, "10.255.0.1").GetID()
		imageID = saveImageNamed(ctx, env, "debian")
	})

	addVirtualMachine := func(name string) *models.Instance {
		return savePlacedInstance(ctx, env, name, nodeID, imageID, models.NewVMDetails("", "", "", ""), network.GetID())
	}

	addVip := func(name string) *models.IPAddress {
		networkID := network.GetID()

		return saveVip(ctx, env, name, &networkID, "10.1.0.100")
	}

	attach := func(vip string, instance string) {
		_, err := commands.NewAttachVipHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, commands.AttachVipCommand{Identifier: vip, Instance: instance})
		Expect(err).NotTo(HaveOccurred())
	}

	detach := func(vip string, instance string) error {
		_, err := commands.NewDetachVipHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, commands.DetachVipCommand{Identifier: vip, Instance: instance})

		return err
	}

	It("takes the vip from the holder and has it converged", func() {
		instance := addVirtualMachine("web")
		vip := addVip("public")

		attach("public", "web")

		versionBefore := adapterOfInstance(ctx, env, instance.GetID()).GetConfigVersion()

		Expect(detach("public", "web")).To(Succeed())

		Expect(vipByID(ctx, env, vip.GetID()).GetDesiredNetworkAdapterID()).To(BeNil())
		Expect(adapterOfInstance(ctx, env, instance.GetID()).GetConfigVersion()).To(Equal(versionBefore + 1))
		Expect(env.Reconciler.ConvergedVips()).To(Equal([]uuid.UUID{vip.GetID(), vip.GetID()}))
	})

	It("finds the vip and the instance by their ids as well as by their names", func() {
		instance := addVirtualMachine("web")
		vip := addVip("public")

		attach("public", "web")

		Expect(detach(vip.GetID().String(), instance.GetID().String())).To(Succeed())

		Expect(vipByID(ctx, env, vip.GetID()).GetDesiredNetworkAdapterID()).To(BeNil())
	})

	It("leaves the vip with its holder when another instance is detached", func() {
		holder := addVirtualMachine("holder")
		addVirtualMachine("other")

		vip := addVip("public")

		attach("public", "holder")

		Expect(detach("public", "other")).To(Succeed())

		holderAdapterID := adapterOfInstance(ctx, env, holder.GetID()).GetID()
		Expect(vipByID(ctx, env, vip.GetID()).GetDesiredNetworkAdapterID()).To(Equal(&holderAdapterID))
		Expect(env.Reconciler.ConvergedVips()).To(HaveLen(1))
	})

	It("does nothing for a vip that nobody holds", func() {
		addVirtualMachine("web")
		addVip("public")

		Expect(detach("public", "web")).To(Succeed())

		Expect(env.Reconciler.ConvergedVips()).To(BeEmpty())
	})

	It("has a vip converged that is still realized on the instance but no longer wanted there", func() {
		instance := addVirtualMachine("web")
		vip := addVip("public")
		adapterID := adapterOfInstance(ctx, env, instance.GetID()).GetID()

		vip.SetNetworkAdapterID(&adapterID)
		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.IPAddresses().Update(vip)
		})).To(Succeed())

		Expect(detach("public", "web")).To(Succeed())

		Expect(env.Reconciler.ConvergedVips()).To(Equal([]uuid.UUID{vip.GetID()}))
	})

	It("refuses a vip that does not exist", func() {
		addVirtualMachine("web")

		Expect(detach("missing", "web")).To(MatchError(models.ErrVipNotFound))
	})

	It("refuses an instance that does not exist", func() {
		addVip("public")

		Expect(detach("public", "missing")).To(MatchError(models.ErrInstanceNotFound))
	})
})
