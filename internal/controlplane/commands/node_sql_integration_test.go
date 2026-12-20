//go:build integration

package commands_test

import (
	"beanstack/api/types"
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("running sql on a node", func() {
	var (
		env   *integrationtest.Environment
		ctx   context.Context
		node  *models.Node
		agent *integrationtest.Agent
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		node, agent = saveNodeWithAgent(ctx, env, "127.0.0.1")
	})

	run := func(identifier string, query string) (commands.NodeSQLResult, error) {
		return commands.NewNodeSQLHandler(env.DBFactory, env.TLSConfigProvider).Handle(ctx, commands.NodeSQLCommand{Node: identifier, Query: query})
	}

	It("sends the query to the agent of the node and answers with what the agent answers", func() {
		answer := &types.SqlResult{Result: &types.SqlResult_Success{Success: &types.SqlResultSuccess{
			Columns: []string{"name"},
			Rows:    []*types.SqlRow{{Row: []string{"vm-1"}}},
		}}}
		agent.AnswerSQLWith(answer)

		result, err := run(node.GetMachineID(), "select name from vms")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Result.GetSuccess().GetColumns()).To(Equal([]string{"name"}))
		Expect(result.Result.GetSuccess().GetRows()[0].GetRow()).To(Equal([]string{"vm-1"}))
		Expect(agent.Calls()).To(ConsistOf(integrationtest.AgentCall{Operation: "node.sql", Subject: "select name from vms"}))
	})

	It("finds the node by its id as well as by its machine id", func() {
		_, err := run(node.GetID().String(), "select 1")

		Expect(err).NotTo(HaveOccurred())
		Expect(agent.Calls()).To(HaveLen(1))
	})

	It("asks the agent of the node that was named", func() {
		_, otherAgent := saveNodeWithAgent(ctx, env, "localhost")

		_, err := run(node.GetMachineID(), "select 1")

		Expect(err).NotTo(HaveOccurred())
		Expect(otherAgent.Calls()).To(BeEmpty())
	})

	It("fails when the agent refuses", func() {
		agent.Refuse(errors.New("broken"))

		_, err := run(node.GetMachineID(), "select 1")

		Expect(err).To(HaveOccurred())
	})

	It("refuses a node that does not exist", func() {
		_, err := run("missing", "select 1")

		Expect(err).To(MatchError(models.ErrNodeNotFound))
		Expect(agent.Calls()).To(BeEmpty())
	})
})
