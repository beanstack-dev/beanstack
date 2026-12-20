package setup

import (
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/db/sqlite"
	"fmt"
)

func Database(c config.DbConfig) (db.Database, error) {
	dbConnection, err := connectToDatabase(c)
	if err != nil {
		return nil, fmt.Errorf("connecting to database: %w", err)
	}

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
