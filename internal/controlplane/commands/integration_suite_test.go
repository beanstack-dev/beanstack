//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/shared/logging"
	"context"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/zap"
)

var database *integrationtest.Database

func TestCommands(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "commands")
}

var _ = BeforeSuite(func(ctx context.Context) {
	logging.Init(false, func(config *zap.Config) {
		config.Level = zap.NewAtomicLevelAt(zap.FatalLevel)
	})

	var err error

	database, err = integrationtest.StartDatabase(ctx, GinkgoT().TempDir())
	Expect(err).NotTo(HaveOccurred())

	DeferCleanup(database.Stop)
})
