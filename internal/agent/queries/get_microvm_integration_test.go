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

var _ = Describe("getting a microvm", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("answers with the microvm the agent stored", func() {
		id := uuid.New()

		_, err := commands.NewCreateMicroVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateMicroVMCommand{ID: id, Image: "debian"})
		Expect(err).NotTo(HaveOccurred())

		result, err := queries.NewGetMicroVMHandler(env.DBFactory).Handle(ctx, queries.GetMicroVMQuery{ID: id})

		Expect(err).NotTo(HaveOccurred())
		Expect(result.MicroVM.GetID()).To(Equal(id))
		Expect(result.MicroVM.GetImage()).To(Equal("debian"))
	})

	It("answers with an error for a microvm the agent has no record of", func() {
		_, err := queries.NewGetMicroVMHandler(env.DBFactory).Handle(ctx, queries.GetMicroVMQuery{ID: uuid.New()})

		Expect(err).To(MatchError(models.ErrMicroVMNotFound))
	})
})
