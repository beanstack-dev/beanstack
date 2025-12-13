package setup

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/orchestration"

	"github.com/The127/ioc"
)

func Orchestration(dc *ioc.DependencyCollection) {
	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) orchestration.Orchestrator {
		dbFactory := ioc.GetDependency[db.Factory](dp)
		return orchestration.NewOrchestrator(dbFactory)
	})
}
