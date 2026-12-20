//go:build integration

package queries_test

import (
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/queries"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("listing images", func() {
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

	list := func() []string {
		result, err := queries.NewListImagesHandler(env.DBFactory).Handle(ctx, queries.ListImagesQuery{})
		Expect(err).NotTo(HaveOccurred())

		names := make([]string, 0, len(result.Images))
		for _, image := range result.Images {
			names = append(names, *image.GetName())
		}

		return names
	}

	It("lists nothing when there are no images", func() {
		Expect(list()).To(BeEmpty())
	})

	It("lists every image", func() {
		saveImage(ctx, env, "debian")
		saveImage(ctx, env, "alpine")

		Expect(list()).To(ConsistOf("debian", "alpine"))
	})
})
