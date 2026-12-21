//go:build integration

package queries_test

import (
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/queries"
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("listing the states of the instances", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	list := func() queries.ListInstanceStatesResult {
		result, err := queries.NewListInstanceStatesHandler(env.DBFactory).Handle(ctx, queries.ListInstanceStatesQuery{})
		Expect(err).NotTo(HaveOccurred())

		return result
	}

	It("answers with nothing on a node without instances", func() {
		result := list()

		Expect(result.VMs).To(BeEmpty())
		Expect(result.MicroVMs).To(BeEmpty())
		Expect(result.Containers).To(BeEmpty())
	})

	It("answers with every vm, microvm and container, each in its own list", func() {
		vmID := uuid.New()
		microVMID := uuid.New()
		containerID := uuid.New()

		_, err := commands.NewCreateVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateVMCommand{ID: vmID, Image: "debian"})
		Expect(err).NotTo(HaveOccurred())

		_, err = commands.NewCreateMicroVMHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateMicroVMCommand{ID: microVMID, Image: "debian"})
		Expect(err).NotTo(HaveOccurred())

		_, err = commands.NewCreateContainerHandler(env.DBFactory, env.Reconciler).Handle(ctx, commands.CreateContainerCommand{ID: containerID, Image: "alpine"})
		Expect(err).NotTo(HaveOccurred())

		result := list()

		Expect(result.VMs).To(HaveLen(1))
		Expect(result.VMs[0].GetID()).To(Equal(vmID))
		Expect(result.MicroVMs).To(HaveLen(1))
		Expect(result.MicroVMs[0].GetID()).To(Equal(microVMID))
		Expect(result.Containers).To(HaveLen(1))
		Expect(result.Containers[0].GetID()).To(Equal(containerID))
	})
})
