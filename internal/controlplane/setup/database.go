package setup

import (
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/db/rqlite"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

func Database(dc *ioc.DependencyCollection, c config.DbConfig) (db.Database, error) {
	dbConnection, err := connectToDatabase(c)
	if err != nil {
		return nil, fmt.Errorf("connecting to database: %w", err)
	}

	ioc.RegisterScoped(dc, func(_ *ioc.DependencyProvider) db.Factory {
		return db.NewDbFactory(dbConnection)
	})
	ioc.RegisterCloseHandler(dc, func(factory db.Factory) error {
		return factory.Close(context.Background())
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
