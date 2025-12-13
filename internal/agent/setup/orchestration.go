package setup

import (
	"beanstack/internal/agent/orchestration"

	"github.com/The127/ioc"
)

func Orchestration(dc *ioc.DependencyCollection) {
	orchestrator := orchestration.NewOrchestrator()

	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) orchestration.Orchestrator {
		return orchestrator
	})
}
