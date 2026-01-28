package setup

import (
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/images"
	"beanstack/internal/agent/reconciler"

	"github.com/The127/ioc"
)

func Reconciler(dc *ioc.DependencyCollection, c config.Config) {
	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) reconciler.Reconciler {
		dbFactory := ioc.GetDependency[db.Factory](dp)
		imageDownloader := images.NewDownloader(
			c.ImageStorageDirectory,
			c.KernelStorageDirectory,
			c.ConvertedOciImageDirectory,
			c.ImageTempStorageDirectory,
			c.OciStorageDirectory,
		)
		return reconciler.New(
			dbFactory,
			imageDownloader,
			c.QemuManagerApi,
			c.MicroVmManagerApi,
			c.ContainerManagerApi,
			c.NetworkManagerApi,
		)
	})
}
