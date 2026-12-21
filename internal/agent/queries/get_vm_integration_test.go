//go:build integration

package queries_test

import (
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/models"
	"beanstack/internal/agent/queries"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("getting a vm", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("answers with the vm the agent stored", func() {
		id := uuid.New()

		_, err := commands.NewCreateVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateVMCommand{ID: id, Image: "debian"})
		Expect(err).NotTo(HaveOccurred())

		result, err := queries.NewGetVMHandler(env.DBFactory).Handle(ctx, queries.GetVMQuery{ID: id})

		Expect(err).NotTo(HaveOccurred())
		Expect(result.VM.GetID()).To(Equal(id))
		Expect(result.VM.GetImage()).To(Equal("debian"))
	})

	It("answers with an error for a vm the agent has no record of", func() {
		_, err := queries.NewGetVMHandler(env.DBFactory).Handle(ctx, queries.GetVMQuery{ID: uuid.New()})

		Expect(err).To(MatchError(models.ErrVMNotFound))
	})
})
