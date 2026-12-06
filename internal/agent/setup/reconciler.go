package setup

import (
	"beanstack/api/types"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"

	"github.com/The127/go-clock"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
)

func Reconciler(dc *ioc.DependencyCollection, c config.Config) {
	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) reconciler.Reconciler {
		dbFactory := ioc.GetDependency[db.Factory](dp)
		eventFanout := ioc.GetDependency[fanout.Fanout[*types.Event]](dp)

		return reconciler.New(
			ioc.GetDependency[clock.Service](dp),
			dbFactory,
			eventFanout,
			c.ImageStorageDirectory,
			c.QemuManagerAPI,
			c.MicroVMManagerAPI,
			c.ContainerManagerAPI,
			c.NetworkManagerAPI,
		)
	})
}
