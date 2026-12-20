//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("resolving an instance name", func() {
	var (
		env     *integrationtest.Environment
		ctx     context.Context
		nodeID  uuid.UUID
		imageID uuid.UUID
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})

		nodeID = saveNode(ctx, env, "10.255.0.1", 4548, "default").GetID()
		imageID = saveImage(ctx, env, "debian").GetID()
	})

	resolve := func(requesterID uuid.UUID, instanceName string, networkName string) (queries.ResolveInstanceNameResult, error) {
		return queries.NewResolveInstanceNameHandler(env.DBFactory).Handle(ctx, queries.ResolveInstanceNameQuery{
			RequestingInstanceID: requesterID,
			InstanceName:         instanceName,
			NetworkName:          networkName,
		})
	}

	It("answers with the addresses of the named instance on the networks of the requester", func() {
		tenant := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		requester := saveInstance(ctx, env, "web", nodeID, imageID, tenant.GetID())
		target := saveInstance(ctx, env, "db", nodeID, imageID, tenant.GetID())
		saveAddress(ctx, env, tenant.GetID(), target.Adapters[tenant.GetID()].GetID(), "10.0.0.6")

		result, err := resolve(requester.Instance.GetID(), "db", "")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Addresses).To(Equal([]queries.ResolvedInstanceAddress{{Address: "10.0.0.6", NetworkName: "tenant"}}))
	})

	It("leaves out the networks the requester is not on", func() {
		tenant := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		storage := saveNetwork(ctx, env, "storage", 101, "10.0.1.0/24")
		requester := saveInstance(ctx, env, "web", nodeID, imageID, tenant.GetID())
		target := saveInstance(ctx, env, "db", nodeID, imageID, tenant.GetID(), storage.GetID())
		saveAddress(ctx, env, tenant.GetID(), target.Adapters[tenant.GetID()].GetID(), "10.0.0.6")
		saveAddress(ctx, env, storage.GetID(), target.Adapters[storage.GetID()].GetID(), "10.0.1.6")

		result, err := resolve(requester.Instance.GetID(), "db", "")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Addresses).To(Equal([]queries.ResolvedInstanceAddress{{Address: "10.0.0.6", NetworkName: "tenant"}}))
	})

	It("answers only for the network that is named", func() {
		tenant := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		storage := saveNetwork(ctx, env, "storage", 101, "10.0.1.0/24")
		requester := saveInstance(ctx, env, "web", nodeID, imageID, tenant.GetID(), storage.GetID())
		target := saveInstance(ctx, env, "db", nodeID, imageID, tenant.GetID(), storage.GetID())
		saveAddress(ctx, env, tenant.GetID(), target.Adapters[tenant.GetID()].GetID(), "10.0.0.6")
		saveAddress(ctx, env, storage.GetID(), target.Adapters[storage.GetID()].GetID(), "10.0.1.6")

		result, err := resolve(requester.Instance.GetID(), "db", "storage")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Addresses).To(Equal([]queries.ResolvedInstanceAddress{{Address: "10.0.1.6", NetworkName: "storage"}}))
	})

	It("refuses a network the requester is not on", func() {
		tenant := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		saveNetwork(ctx, env, "storage", 101, "10.0.1.0/24")
		requester := saveInstance(ctx, env, "web", nodeID, imageID, tenant.GetID())

		_, err := resolve(requester.Instance.GetID(), "db", "storage")

		Expect(err).To(MatchError(models.ErrRequestingInstanceNotOnNetwork))
	})

	It("answers with every instance that carries the name as an alias", func() {
		tenant := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		requester := saveInstance(ctx, env, "web", nodeID, imageID, tenant.GetID())
		first := saveInstanceWithAliases(ctx, env, "db-1", nodeID, imageID, []string{"db"}, tenant.GetID())
		second := saveInstanceWithAliases(ctx, env, "db-2", nodeID, imageID, []string{"db"}, tenant.GetID())
		saveAddress(ctx, env, tenant.GetID(), first.Adapters[tenant.GetID()].GetID(), "10.0.0.6")
		saveAddress(ctx, env, tenant.GetID(), second.Adapters[tenant.GetID()].GetID(), "10.0.0.7")

		result, err := resolve(requester.Instance.GetID(), "db", "")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Addresses).To(ConsistOf(
			queries.ResolvedInstanceAddress{Address: "10.0.0.6", NetworkName: "tenant"},
			queries.ResolvedInstanceAddress{Address: "10.0.0.7", NetworkName: "tenant"},
		))
	})

	It("refuses a name that no instance on the networks of the requester has", func() {
		tenant := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		requester := saveInstance(ctx, env, "web", nodeID, imageID, tenant.GetID())

		_, err := resolve(requester.Instance.GetID(), "missing", "")

		Expect(err).To(MatchError(models.ErrInstanceNameNotResolved))
	})

	It("refuses an instance that shares no network with the requester", func() {
		tenant := saveNetwork(ctx, env, "tenant", 100, "10.0.0.0/24")
		storage := saveNetwork(ctx, env, "storage", 101, "10.0.1.0/24")
		requester := saveInstance(ctx, env, "web", nodeID, imageID, tenant.GetID())
		target := saveInstance(ctx, env, "db", nodeID, imageID, storage.GetID())
		saveAddress(ctx, env, storage.GetID(), target.Adapters[storage.GetID()].GetID(), "10.0.1.6")

		_, err := resolve(requester.Instance.GetID(), "db", "")

		Expect(err).To(MatchError(models.ErrInstanceNameNotResolved))
	})
})
