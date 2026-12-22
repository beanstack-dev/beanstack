//go:build integration

package commands_test

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/storagemanager/integrationtest"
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

func startVolumeService() *integrationtest.VolumeService {
	volumeService := integrationtest.StartVolumeService()
	DeferCleanup(volumeService.Stop)

	return volumeService
}
