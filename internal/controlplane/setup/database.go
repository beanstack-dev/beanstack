package setup

import (
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/db/rqlite"
	"fmt"
)

func Database(c config.DbConfig) (db.Database, error) {
	switch c.Mode {
	case config.DbModeRqlite:
		dbConnection, err := rqlite.NewRqliteDatabase(c.Rqlite.Address)
		if err != nil {
			return nil, fmt.Errorf("connecting to database: %w", err)
		}

		return dbConnection, nil

	default:
		return nil, fmt.Errorf("unsupported db mode: %s", c.Mode)
	}
}
