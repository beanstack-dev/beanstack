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

var _ = Describe("getting a container", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	It("answers with the container the agent stored", func() {
		id := uuid.New()

		_, err := commands.NewCreateContainerHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateContainerCommand{ID: id, Image: "debian"})
		Expect(err).NotTo(HaveOccurred())

		result, err := queries.NewGetContainerHandler(env.DBFactory).Handle(ctx, queries.GetContainerQuery{ID: id})

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Container.GetID()).To(Equal(id))
		Expect(result.Container.GetImage()).To(Equal("debian"))
	})

	It("answers with an error for a container the agent has no record of", func() {
		_, err := queries.NewGetContainerHandler(env.DBFactory).Handle(ctx, queries.GetContainerQuery{ID: uuid.New()})

		Expect(err).To(MatchError(models.ErrContainerNotFound))
	})
})
