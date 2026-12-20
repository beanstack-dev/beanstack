//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("claiming a vip", func() {
	var (
		env       *integrationtest.Environment
		ctx       context.Context
		imageName string
	)

	BeforeEach(func(specCtx SpecContext) {
		var err error

		env, err = integrationtest.NewEnvironment(database)
		Expect(err).NotTo(HaveOccurred())

		ctx = context.WithoutCancel(specCtx)

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})

		imageName = createImage(ctx, env, "debian")

		node := models.NewNode(uuid.NewString(), []byte(uuid.NewString()), "10.255.0.1", 4547, 4548, "default", "x86_64", 8, 16*gib, 200*gib)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Nodes().Insert(node)
		})).To(Succeed())
	})

	addNetwork := func(name string, vlanID uint32) uuid.UUID {
		command := commands.CreateNetworkCommand{
			ID:        uuid.New(),
			Name:      name,
			Transport: commands.VlanTransport{VlanID: vlanID},
			Subnet:    "10.1.0.0/24",
			IpamMode:  models.IpamModeAuto,
			DNSMode:   models.DNSModeDefault,
		}

		_, err := commands.NewCreateNetworkHandler(env.DBFactory, env.IdentifierLookup).Handle(ctx, command)
		Expect(err).NotTo(HaveOccurred())

		return command.ID
	}

	addPlacedInstance := func(name string, networkName string) uuid.UUID {
		command := commands.CreateInstanceCommand{
			ID:           uuid.New(),
			Name:         name,
			Image:        imageName,
			Arch:         "x86_64",
			CPUCount:     1,
			RAMBytes:     baselineRAM,
			DiskBytes:    baselineDisk,
			DesiredState: models.InstanceStateRunning,
			Details:      commands.VMDetails{},
			Networks:     []commands.CreateInstanceNetwork{{Identifier: networkName, MacAddress: randomMac()}},
		}

		_, err := commands.NewCreateInstanceHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, command)
		Expect(err).NotTo(HaveOccurred())

		dbContext, err := env.DBFactory.NewContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(command.ID))
		Expect(err).NotTo(HaveOccurred())

		instance.SetReservationStatus(models.ReservationStatusPlaced)
		dbContext.Instances().Update(instance)
		Expect(dbContext.SaveChanges(ctx)).To(Succeed())

		return command.ID
	}

	addVip := func(name string, networkID uuid.UUID, address string) uuid.UUID {
		vip := models.NewFloatingIPAddress(name, &networkID, address)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.IPAddresses().Insert(vip)
		})).To(Succeed())

		return vip.GetID()
	}

	claim := func(instanceID uuid.UUID, vip string) (commands.ClaimVipResult, error) {
		return commands.NewClaimVipHandler(env.DBFactory, env.Reconciler, env.IdentifierLookup).Handle(ctx, commands.ClaimVipCommand{RequestingInstanceID: instanceID, Identifier: vip})
	}

	adapterOf := func(instanceID uuid.UUID) *models.NetworkAdapter {
		dbContext, err := env.DBFactory.NewContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instanceID))
		Expect(err).NotTo(HaveOccurred())

		return adapter
	}

	desiredAdapterOf := func(vipID uuid.UUID) *uuid.UUID {
		dbContext, err := env.DBFactory.NewContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		vip, err := dbContext.IPAddresses().Find(ctx, vipID)
		Expect(err).NotTo(HaveOccurred())

		return vip.GetDesiredNetworkAdapterID()
	}

	It("gives a free vip to the instance, without taking it from anyone, and has it converged", func() {
		networkID := addNetwork("tenant", 100)
		instanceID := addPlacedInstance("web", "tenant")
		vipID := addVip("public", networkID, "10.1.0.100")

		result, err := claim(instanceID, "public")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Taken).To(BeFalse())
		Expect(result.Address).To(Equal("10.1.0.100"))

		adapterID := adapterOf(instanceID).GetID()
		Expect(desiredAdapterOf(vipID)).To(Equal(&adapterID))
		Expect(env.Reconciler.ConvergedVips()).To(Equal([]uuid.UUID{vipID}))
	})

	It("takes a vip from the instance that holds it and says so", func() {
		networkID := addNetwork("tenant", 100)
		holderID := addPlacedInstance("old", "tenant")
		claimerID := addPlacedInstance("new", "tenant")
		vipID := addVip("public", networkID, "10.1.0.100")

		_, err := claim(holderID, "public")
		Expect(err).NotTo(HaveOccurred())

		result, err := claim(claimerID, "public")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Taken).To(BeTrue())

		claimerAdapterID := adapterOf(claimerID).GetID()
		Expect(desiredAdapterOf(vipID)).To(Equal(&claimerAdapterID))
	})

	It("does not report a take when the instance claims a vip it already holds", func() {
		networkID := addNetwork("tenant", 100)
		instanceID := addPlacedInstance("web", "tenant")

		addVip("public", networkID, "10.1.0.100")

		_, err := claim(instanceID, "public")
		Expect(err).NotTo(HaveOccurred())

		result, err := claim(instanceID, "public")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Taken).To(BeFalse())
	})

	It("finds the vip by its id as well as by its name", func() {
		networkID := addNetwork("tenant", 100)
		instanceID := addPlacedInstance("web", "tenant")
		vipID := addVip("public", networkID, "10.1.0.100")

		_, err := claim(instanceID, vipID.String())

		Expect(err).NotTo(HaveOccurred())
	})

	It("refuses a vip that does not exist", func() {
		networkID := addNetwork("tenant", 100)
		instanceID := addPlacedInstance("web", "tenant")

		addVip("public", networkID, "10.1.0.100")

		_, err := claim(instanceID, "missing")

		Expect(err).To(MatchError(models.ErrVipNotFound))
		Expect(env.Reconciler.ConvergedVips()).To(BeEmpty())
	})

	It("refuses an instance that does not exist", func() {
		networkID := addNetwork("tenant", 100)
		addVip("public", networkID, "10.1.0.100")

		_, err := claim(uuid.New(), "public")

		Expect(err).To(MatchError(models.ErrInstanceNotFound))
		Expect(env.Reconciler.ConvergedVips()).To(BeEmpty())
	})

	It("refuses an instance that is not on the vip's network", func() {
		addNetwork("tenant", 100)
		otherID := addNetwork("other", 101)
		instanceID := addPlacedInstance("web", "tenant")

		addVip("public", otherID, "10.1.0.100")

		_, err := claim(instanceID, "public")

		Expect(err).To(HaveOccurred())
		Expect(env.Reconciler.ConvergedVips()).To(BeEmpty())
	})
})
