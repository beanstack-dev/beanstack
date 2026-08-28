package setup

import (
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/sweeper"

	"github.com/The127/ioc"
)

func Sweeper(dc *ioc.DependencyCollection, c config.Config) {
	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) sweeper.Sweeper {
		dbFactory := ioc.GetDependency[db.Factory](dp)
		return sweeper.New(
			dbFactory,
			c.QemuManagerApi,
			c.MicroVmManagerApi,
			c.ContainerManagerApi,
		)
	})
}
