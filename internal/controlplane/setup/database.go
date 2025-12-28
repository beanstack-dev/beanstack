package setup

import (
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/db/rqlite"
	"beanstack/internal/utils/logging"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

func Database(dc *ioc.DependencyCollection, ctx context.Context, c config.DbConfig) (db.Database, error) {
	dbConnection, err := connectToDatabase(c)
	if err != nil {
		return nil, fmt.Errorf("connecting to database: %w", err)
	}

	err = dbConnection.InitLeaderLock(ctx)
	if err != nil {
		return nil, fmt.Errorf("initializing leader lock: %w", err)
	}

	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) db.Factory {
		return db.NewFactory(dbConnection)
	})

	ioc.RegisterScoped(dc, func(dp *ioc.DependencyProvider) db.Context {
		dbFactory := ioc.GetDependency[db.Factory](dp)
		dbContext, err := dbFactory.NewContext(context.TODO())
		if err != nil {
			logging.Logger.Panicf("failed to create db context: %s", err)
		}

		return dbContext
	})
	ioc.RegisterCloseHandler(dc, func(dbContext db.Context) error {
		err := dbContext.SaveChanges(context.TODO())
		if err != nil {
			return fmt.Errorf("saving dbcontext: %w", err)
		}

		return nil
	})

	return dbConnection, nil
}

func connectToDatabase(c config.DbConfig) (db.Database, error) {
	var dbConnection db.Database
	var err error

	switch c.Mode {
	case config.DbModeRqlite:
		dbConnection, err = rqlite.NewRqliteDatabase(c.Rqlite.Address)

	default:
		return nil, fmt.Errorf("unsupported db mode: %s", c.Mode)
	}

	return dbConnection, err
}
