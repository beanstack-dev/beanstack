package setup

import (
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/db/sqlite"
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

	return dbConnection, nil
}

func connectToDatabase(c config.DbConfig) (db.Database, error) {
	var dbConnection db.Database
	var err error

	switch c.Mode {
	case config.DbModeSqlite:
		dbConnection, err = sqlite.NewSqliteDatabase()

	default:
		return nil, fmt.Errorf("unsupported db mode: %s", c.Mode)
	}

	return dbConnection, err
}
