package setup

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"context"

	"github.com/The127/ioc"
)

func Services(dc *ioc.DependencyCollection, imageStoragePath string, imageTempPath string, southboundAddress string) {
	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) services.IdentifierLookup {
		dbFactory := ioc.GetDependency[db.Factory](dp)

		dbContext, err := dbFactory.NewContext(context.TODO())
		if err != nil {
			logging.Logger.Panicf("failed to create db context for identifier cache: %s", err)
		}

		return services.NewIdentifierLookup(dbContext)
	})

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) services.AgentConnector {
		return services.NewAgentConnector(ioc.GetDependency[tlsConfig.Provider](dp))
	})
	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) services.ImageStorage {
		return services.NewImageStorage(imageStoragePath, imageTempPath)
	})
	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) services.Southbound {
		return services.Southbound{Address: southboundAddress}
	})
}
