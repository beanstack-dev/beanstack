package setup

import (
	"beanstack/internal/controlplane/commands"

	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

func Commands(dc *ioc.DependencyCollection) {
	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) mediatr.Mediator {
		return commands.NewMediator()
	})
}
