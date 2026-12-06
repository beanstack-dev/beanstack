package setup

import (
	"beanstack/api/types"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/sweeper"

	"github.com/The127/go-clock"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
)

func Sweeper(dc *ioc.DependencyCollection, c config.Config) {
	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) sweeper.Sweeper {
		dbFactory := ioc.GetDependency[db.Factory](dp)
		eventFanout := ioc.GetDependency[fanout.Fanout[*types.Event]](dp)

		return sweeper.New(
			ioc.GetDependency[clock.Service](dp),
			dbFactory,
			eventFanout,
			c.QemuManagerAPI,
			c.MicroVMManagerAPI,
			c.ContainerManagerAPI,
		)
	})
}
