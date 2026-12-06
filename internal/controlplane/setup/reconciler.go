package setup

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"

	"github.com/The127/ioc"
)

func Reconciler(dc *ioc.DependencyCollection, cephConfigPath string) {
	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) reconciler.Reconciler {
		dbFactory := ioc.GetDependency[db.Factory](dp)

		return reconciler.New(
			dbFactory,
			dp,
			cephConfigPath,
		)
	})
}
