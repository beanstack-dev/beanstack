//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/shared/healthCheck"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("checking the health of a node", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		DeferCleanup(func(cleanupCtx SpecContext) {
			Expect(database.Reset(cleanupCtx)).To(Succeed())
		})
	})

	startHealthServer := func(response healthCheck.Response) int {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.URL.Path != "/health" {
				writer.WriteHeader(http.StatusNotFound)

				return
			}

			Expect(json.NewEncoder(writer).Encode(response)).To(Succeed())
		}))

		DeferCleanup(server.Close)

		_, port, err := net.SplitHostPort(server.Listener.Addr().String())
		Expect(err).NotTo(HaveOccurred())

		healthPort, err := strconv.Atoi(port)
		Expect(err).NotTo(HaveOccurred())

		return healthPort
	}

	check := func(identifier string) (queries.NodeHealthCheckResult, error) {
		return queries.NewNodeHealthCheckHandler(env.DBFactory).Handle(ctx, queries.NodeHealthCheckQuery{Node: identifier})
	}

	It("returns what the health endpoint of the node answers", func() {
		healthPort := startHealthServer(healthCheck.Response{
			Status: healthCheck.StatusDegraded,
			Services: map[string]healthCheck.CheckResult{
				"agent": {Status: healthCheck.StatusOK},
				"disk":  {Status: healthCheck.StatusFailed, Reason: "full"},
			},
		})
		node := saveNode(ctx, env, "127.0.0.1", healthPort, "default")

		result, err := check(node.GetMachineID())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Health.Status).To(Equal(healthCheck.StatusDegraded))
		Expect(result.Health.Services).To(Equal(map[string]healthCheck.CheckResult{
			"agent": {Status: healthCheck.StatusOK},
			"disk":  {Status: healthCheck.StatusFailed, Reason: "full"},
		}))
	})

	It("finds the node by its id as well as by its machine id", func() {
		healthPort := startHealthServer(healthCheck.Response{Status: healthCheck.StatusOK})
		node := saveNode(ctx, env, "127.0.0.1", healthPort, "default")

		result, err := check(node.GetID().String())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Health.Status).To(Equal(healthCheck.StatusOK))
	})

	It("asks the node that was named when there are several", func() {
		healthyPort := startHealthServer(healthCheck.Response{Status: healthCheck.StatusOK})
		failedPort := startHealthServer(healthCheck.Response{Status: healthCheck.StatusFailed})

		saveNode(ctx, env, "127.0.0.1", healthyPort, "default")
		failed := saveNode(ctx, env, "localhost", failedPort, "default")

		result, err := check(failed.GetMachineID())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Health.Status).To(Equal(healthCheck.StatusFailed))
	})

	PIt("finds a node by a machine id in the format of /etc/machine-id", func() {
		healthPort := startHealthServer(healthCheck.Response{Status: healthCheck.StatusOK})
		node := models.NewNode("4f1c0a7e9b2d4c3a8e5f6a7b8c9d0e1f", []byte("fingerprint"), "127.0.0.1", 4547, healthPort, "default", "x86_64", 8, 16<<30, 200<<30)

		Expect(env.Save(ctx, func(dbContext db.Context) {
			dbContext.Nodes().Insert(node)
		})).To(Succeed())

		result, err := check("4f1c0a7e9b2d4c3a8e5f6a7b8c9d0e1f")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Health.Status).To(Equal(healthCheck.StatusOK))
	})

	It("refuses a node that does not exist", func() {
		_, err := check("missing")

		Expect(err).To(MatchError(models.ErrNodeNotFound))
	})

	It("fails when the node does not answer", func() {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		closedPort := listener.Addr().(*net.TCPAddr).Port
		Expect(listener.Close()).To(Succeed())

		node := saveNode(ctx, env, "127.0.0.1", closedPort, "default")

		_, err = check(node.GetMachineID())

		Expect(err).To(HaveOccurred())
	})
})
