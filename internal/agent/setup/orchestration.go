package setup

import (
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/orchestration"

	"github.com/The127/ioc"
)

func Orchestration(dc *ioc.DependencyCollection, c config.OrchestratorConfig) {
	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) orchestration.Orchestrator {
		dbFactory := ioc.GetDependency[db.Factory](dp)
		return orchestration.NewOrchestrator(dbFactory, orchestration.OrchestratorConfiguration{
			OvmfFirmwarePath:         c.OvmfFirmwarePath,
			OvmfVarsPath:             c.OvmfVarsPath,
			InstanceStorageDirectory: c.InstanceStorageDirectory,
			ImageStorageDirectory:    c.ImageStorageDirectory,
		})
	})
}
