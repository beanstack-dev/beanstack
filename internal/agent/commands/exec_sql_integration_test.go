//go:build integration

package commands_test

import (
	"beanstack/api/types"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("running sql on the agent database", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	run := func(query string) *types.SqlResult {
		result, err := commands.NewExecSQLHandler(env.DBFactory).Handle(ctx, commands.ExecSQLCommand{Query: query})
		Expect(err).NotTo(HaveOccurred())

		return result.Result
	}

	It("answers with the columns and the rows as text, and NULL for a missing value", func() {
		result := run("select 1 as one, null as missing, 'x' as letter")

		Expect(result.GetSuccess().GetColumns()).To(Equal([]string{"one", "missing", "letter"}))
		Expect(result.GetSuccess().GetRows()).To(HaveLen(1))
		Expect(result.GetSuccess().GetRows()[0].GetRow()).To(Equal([]string{"1", "NULL", "x"}))
	})

	It("reads what the agent stored", func() {
		id := uuid.New()

		_, err := commands.NewCreateVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateVMCommand{ID: id, Image: "debian"})
		Expect(err).NotTo(HaveOccurred())

		result := run("select count(*) from vms")

		Expect(result.GetSuccess().GetRows()[0].GetRow()).To(Equal([]string{"1"}))
	})

	It("answers with the message of the database for a query that is wrong, and not with an error", func() {
		result := run("select from nowhere")

		Expect(result.GetError().GetMessage()).NotTo(BeEmpty())
		Expect(result.GetSuccess()).To(BeNil())
	})
})
