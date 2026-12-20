//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("attaching a vip", func() {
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

	attach := func(command commands.AttachVipCommand) (commands.AttachVipResult, error) {
		return commands.NewAttachVipHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, command)
	}

	addVirtualMachine := func(name string) *models.Instance {
		return savePlacedInstance(ctx, env, name, nodeID, imageID, models.NewVMDetails("", "", "", ""), network.GetID())
	}

	addVip := func(name string) *models.IPAddress {
		networkID := network.GetID()

		return saveVip(ctx, env, name, &networkID, "10.1.0.100")
	}

	It("makes the instance the holder of a free vip and has the vip converged", func() {
		instance := addVirtualMachine("web")
		vip := addVip("public")

		result, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "web"})

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Taken).To(BeFalse())

		adapterID := adapterOfInstance(ctx, env, instance.GetID()).GetID()
		Expect(vipByID(ctx, env, vip.GetID()).GetDesiredNetworkAdapterID()).To(Equal(&adapterID))
		Expect(env.Reconciler.ConvergedVips()).To(Equal([]uuid.UUID{vip.GetID()}))
	})

	It("tells the adapter of the new holder that its configuration changed", func() {
		instance := addVirtualMachine("web")

		addVip("public")

		versionBefore := adapterOfInstance(ctx, env, instance.GetID()).GetConfigVersion()

		_, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "web"})
		Expect(err).NotTo(HaveOccurred())

		Expect(adapterOfInstance(ctx, env, instance.GetID()).GetConfigVersion()).To(Equal(versionBefore + 1))
	})

	It("finds the vip and the instance by their ids as well as by their names", func() {
		instance := addVirtualMachine("web")
		vip := addVip("public")

		_, err := attach(commands.AttachVipCommand{Identifier: vip.GetID().String(), Instance: instance.GetID().String()})

		Expect(err).NotTo(HaveOccurred())
	})

	It("refuses a vip another instance holds, and leaves it with that instance", func() {
		holder := addVirtualMachine("old")
		addVirtualMachine("new")

		vip := addVip("public")

		_, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "old"})
		Expect(err).NotTo(HaveOccurred())

		_, err = attach(commands.AttachVipCommand{Identifier: "public", Instance: "new"})

		Expect(err).To(MatchError(models.ErrVipHeldByAnotherInstance))

		holderAdapterID := adapterOfInstance(ctx, env, holder.GetID()).GetID()
		Expect(vipByID(ctx, env, vip.GetID()).GetDesiredNetworkAdapterID()).To(Equal(&holderAdapterID))
	})

	It("moves a vip from the instance that holds it when told to take it, and says so", func() {
		addVirtualMachine("old")
		taker := addVirtualMachine("new")
		vip := addVip("public")

		_, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "old"})
		Expect(err).NotTo(HaveOccurred())

		result, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "new", Take: true})

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Taken).To(BeTrue())

		takerAdapterID := adapterOfInstance(ctx, env, taker.GetID()).GetID()
		Expect(vipByID(ctx, env, vip.GetID()).GetDesiredNetworkAdapterID()).To(Equal(&takerAdapterID))
	})

	It("does not report a take when the instance already holds the vip", func() {
		addVirtualMachine("web")
		addVip("public")

		_, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "web"})
		Expect(err).NotTo(HaveOccurred())

		result, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "web", Take: true})

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Taken).To(BeFalse())
	})

	It("refuses an external vip", func() {
		addVirtualMachine("web")
		saveVip(ctx, env, "external", nil, "203.0.113.10")

		_, err := attach(commands.AttachVipCommand{Identifier: "external", Instance: "web"})

		Expect(err).To(MatchError(models.ErrExternalVipNotAttachable))
		Expect(env.Reconciler.ConvergedVips()).To(BeEmpty())
	})

	It("refuses a network for a vip that is bound to its own network", func() {
		addVirtualMachine("web")
		addVip("public")

		_, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "web", Network: "tenant"})

		Expect(err).To(MatchError(models.ErrNetworkOnlyForExternalVips))
	})

	It("refuses an instance that is not placed yet", func() {
		addVip("public")

		pending := saveInstance(ctx, env, "web", nodeID, imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""), network.GetID())

		_, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: pending.GetName()})

		Expect(err).To(MatchError(models.ErrInstanceNotPlaced))
		Expect(env.Reconciler.ConvergedVips()).To(BeEmpty())
	})

	It("refuses a container", func() {
		addVip("public")
		savePlacedInstance(ctx, env, "box", nodeID, imageID, models.NewContainerDetails(nil), network.GetID())

		_, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "box"})

		Expect(err).To(MatchError(models.ErrVipOnContainer))
	})

	It("refuses an instance that is not on the network of the vip", func() {
		other := saveNetwork(ctx, env, "other", 101, "10.2.0.0/24", models.IpamModeAuto)

		addVip("public")
		savePlacedInstance(ctx, env, "web", nodeID, imageID, models.NewVMDetails("", "", "", ""), other.GetID())

		_, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "web"})

		Expect(err).To(MatchError(models.ErrInstanceHasNoAdapterOnVipNetwork))
	})

	It("refuses a vip that does not exist", func() {
		addVirtualMachine("web")

		_, err := attach(commands.AttachVipCommand{Identifier: "missing", Instance: "web"})

		Expect(err).To(MatchError(models.ErrVipNotFound))
	})

	It("refuses an instance that does not exist", func() {
		addVip("public")

		_, err := attach(commands.AttachVipCommand{Identifier: "public", Instance: "missing"})

		Expect(err).To(MatchError(models.ErrInstanceNotFound))
		Expect(env.Reconciler.ConvergedVips()).To(BeEmpty())
	})
})
