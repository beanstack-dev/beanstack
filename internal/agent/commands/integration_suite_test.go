//go:build integration

package commands_test

import (
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/shared/logging"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/zap"
)

func TestCommands(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "commands")
}

var _ = BeforeSuite(func() {
	logging.Init(false, func(config *zap.Config) {
		config.Level = zap.NewAtomicLevelAt(zap.FatalLevel)
	})
})

func newEnvironment() *integrationtest.Environment {
	env, err := integrationtest.NewEnvironment(GinkgoT().TempDir())
	Expect(err).NotTo(HaveOccurred())

	DeferCleanup(env.Stop)

	return env
}
