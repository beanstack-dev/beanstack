//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("running sql on the control plane", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)
	})

	run := func(query string) (commands.ControlPlaneSQLResult, error) {
		return commands.NewControlPlaneSQLHandler(env.DBFactory).Handle(ctx, commands.ControlPlaneSQLCommand{Query: query})
	}

	It("answers a query with its columns and rows", func() {
		savePool(ctx, env, "fast", models.NewLocalPoolDetails())
		savePool(ctx, env, "slow", models.NewLocalPoolDetails())

		result, err := run("select name from pools order by name")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Result.GetSuccess().GetColumns()).To(Equal([]string{"name"}))

		var names []string
		for _, row := range result.Result.GetSuccess().GetRows() {
			names = append(names, row.GetRow()...)
		}

		Expect(names).To(Equal([]string{"fast", "slow"}))
	})

	It("answers a query without rows with its columns only", func() {
		result, err := run("select name from pools")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Result.GetSuccess().GetColumns()).To(Equal([]string{"name"}))
		Expect(result.Result.GetSuccess().GetRows()).To(BeEmpty())
	})

	It("shows a null value as NULL", func() {
		savePool(ctx, env, "fast", models.NewLocalPoolDetails())

		result, err := run("select status_error from pools")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Result.GetSuccess().GetRows()[0].GetRow()).To(Equal([]string{"NULL"}))
	})

	It("answers a query that is not valid sql with the message of the database, not with an error", func() {
		result, err := run("select from nowhere")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Result.GetError().GetMessage()).NotTo(BeEmpty())
	})
})
