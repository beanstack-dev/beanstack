//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/controlplane/services"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("joining a worker node", func() {
	const controlPlaneAddress = "10.0.0.1:8443"

	var (
		env   *integrationtest.Environment
		ctx   context.Context
		agent *integrationtest.Agent
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		agent = env.StartAgent()

		DeferCleanup(agent.Stop)
	})

	join := func(command commands.JoinWorkerNodeCommand) error {
		_, err := commands.NewJoinWorkerNodeHandler(env.DBFactory, env.TLSConfigProvider, services.Southbound{Address: controlPlaneAddress}).Handle(ctx, command)

		return err
	}

	joinAgent := func() error {
		return join(commands.JoinWorkerNodeCommand{NodeHost: "127.0.0.1", NodePort: int32(agent.Port()), NodePool: "default"})
	}

	nodes := func() []*models.Node {
		result, err := queries.NewListWorkerNodesHandler(env.DBFactory).Handle(ctx, queries.ListWorkerNodesQuery{})
		Expect(err).NotTo(HaveOccurred())

		return result.Nodes
	}

	It("records the node as the agent describes it, in the node pool it was given", func() {
		Expect(join(commands.JoinWorkerNodeCommand{NodeHost: "127.0.0.1", NodePort: int32(agent.Port()), NodePool: "gpu"})).To(Succeed())

		Expect(nodes()).To(HaveLen(1))

		node := nodes()[0]
		Expect(node.GetMachineID()).To(Equal(integrationtest.AgentMachineID))
		Expect(node.GetAddress()).To(Equal("127.0.0.1"))
		Expect(node.GetNodePool()).To(Equal("gpu"))
		Expect(node.GetArch()).To(Equal("x86_64"))
		Expect(node.GetMgmtPort()).To(Equal(4547))
		Expect(node.GetHealthPort()).To(Equal(4548))
		Expect(node.GetCPUCount()).To(Equal(uint32(8)))
		Expect(node.GetRAMBytes()).To(Equal(16 * gib))
		Expect(node.GetDiskBytes()).To(Equal(200 * gib))
		Expect(node.GetCertificateFingerprint()).To(Equal([]byte{0x0a, 0x0b, 0x0c}))
	})

	It("tells the agent where the control plane is and confirms the bootstrap", func() {
		Expect(joinAgent()).To(Succeed())

		Expect(agent.Calls()).To(ConsistOf(integrationtest.AgentCall{Operation: "bootstrap.join", Subject: controlPlaneAddress}))
		Expect(agent.ConfirmedBootstraps()).To(Equal(1))
	})

	It("marks the node as joined so that the hub connects to it", func() {
		Expect(joinAgent()).To(Succeed())

		dbContext, err := env.DBFactory.NewContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		joined, err := dbContext.JoinedNodes().List(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(joined).To(HaveLen(1))
		Expect(joined[0].GetID()).To(Equal(nodes()[0].GetID()))
	})

	It("does not record a node twice that joins again, and confirms it again", func() {
		Expect(joinAgent()).To(Succeed())
		Expect(joinAgent()).To(Succeed())

		Expect(nodes()).To(HaveLen(1))
		Expect(agent.ConfirmedBootstraps()).To(Equal(2))
	})

	It("trusts the node by the fingerprint it was given", func() {
		Expect(join(commands.JoinWorkerNodeCommand{NodeHost: "127.0.0.1", NodePort: int32(agent.Port()), NodeFingerprint: []byte{0xfe, 0xed}})).To(Succeed())

		Expect(env.TLSConfigProvider.FingerprintsUsed()).To(Equal([][]byte{{0xfe, 0xed}}))
		Expect(env.TLSConfigProvider.UnverifiedUsed()).To(BeZero())
	})

	It("trusts the node without verification when it was given no fingerprint", func() {
		Expect(joinAgent()).To(Succeed())

		Expect(env.TLSConfigProvider.UnverifiedUsed()).To(Equal(1))
		Expect(env.TLSConfigProvider.FingerprintsUsed()).To(BeEmpty())
	})

	It("records nothing when the agent refuses the bootstrap", func() {
		agent.Refuse(errors.New("already bootstrapped"))

		Expect(joinAgent()).To(HaveOccurred())

		Expect(nodes()).To(BeEmpty())
		Expect(agent.ConfirmedBootstraps()).To(BeZero())
	})

	It("says the node is unreachable when nothing listens at its address", func() {
		server := httptest.NewServer(http.NotFoundHandler())
		_, port, err := net.SplitHostPort(server.Listener.Addr().String())
		Expect(err).NotTo(HaveOccurred())
		server.Close()

		portNumber, err := net.LookupPort("tcp", port)
		Expect(err).NotTo(HaveOccurred())

		err = join(commands.JoinWorkerNodeCommand{NodeHost: "127.0.0.1", NodePort: int32(portNumber), NodePool: "default"})

		Expect(err).To(MatchError(models.ErrNodeUnreachable))
		Expect(nodes()).To(BeEmpty())
	})
})
