package setup

import (
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/db/sqlite"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

func Database(dc *ioc.DependencyCollection, c config.DbConfig) (db.Database, error) {
	dbConnection, err := connectToDatabase(c)
	if err != nil {
		return nil, fmt.Errorf("connecting to database: %w", err)
	}

	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) db.Factory {
		return db.NewDbFactory(dbConnection)
	})

	ioc.RegisterScoped(dc, func(dp *ioc.DependencyProvider) db.Context {
		dbFactory := ioc.GetDependency[db.Factory](dp)

		dbContext, err := dbFactory.NewDbContext(context.TODO())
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
	var (
		dbConnection db.Database
		err          error
	)

	switch c.Mode {
	case config.DbModeSqlite:
		dbConnection, err = sqlite.NewSqliteDatabase(c.Sqlite)

	default:
		return nil, fmt.Errorf("unsupported db mode: %s", c.Mode)
	}

	return dbConnection, err
}
