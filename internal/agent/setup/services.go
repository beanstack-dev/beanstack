package setup

import (
	"beanstack/internal/agent/services"

	"github.com/The127/ioc"
)

func Services(dc *ioc.DependencyCollection) {
	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) services.TerminalService {
		return services.NewTerminalService()
	})
}
