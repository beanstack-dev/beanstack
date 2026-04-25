package setup

import (
	"beanstack/api/types"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/utils/fanout"

	"github.com/The127/ioc"
)

func Reconciler(dc *ioc.DependencyCollection, c config.Config) {
	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) reconciler.Reconciler {
		dbFactory := ioc.GetDependency[db.Factory](dp)
		eventFanout := ioc.GetDependency[fanout.Fanout[*types.Event]](dp)
		return reconciler.New(
			dbFactory,
			eventFanout,
			c.QemuManagerApi,
			c.MicroVmManagerApi,
			c.ContainerManagerApi,
			c.NetworkManagerApi,
			c.ImageManagerApi,
		)
	})
}
