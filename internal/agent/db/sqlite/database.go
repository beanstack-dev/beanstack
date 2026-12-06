package sqlite

import (
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/logging"
	"context"
	"database/sql"
	"embed"
	"fmt"

	_ "github.com/mattn/go-sqlite3" //nolint:revive // Registers the sqlite3 database/sql driver.
	migrate "github.com/rubenv/sql-migrate"
)

//go:embed migrations/*
var migrations embed.FS

type database struct {
	db *sql.DB
}

func NewSqliteDatabase(c config.SqliteConfig) (db.Database, error) {
	logging.Logger.Infof("connecting to sqlite db at %s", c.File)

	dbConnection, err := sql.Open("sqlite3", fmt.Sprintf("file:%s?_foreign_keys=on", c.File))
	if err != nil {
		return nil, fmt.Errorf("opening sqlite db: %w", err)
	}

	return &database{
		db: dbConnection,
	}, nil
}

func (d database) Migrate(ctx context.Context) error {
	migrationSource := migrate.EmbedFileSystemMigrationSource{
		FileSystem: migrations,
		Root:       "migrations",
	}

	logging.FromContext(ctx).Infof("applying migrations...")

	n, err := migrate.ExecContext(ctx, d.db, "sqlite3", migrationSource, migrate.Up)
	if err != nil {
		return fmt.Errorf("failed to apply migrations: %w", err)
	}

	logging.FromContext(ctx).Infof("applied %d migrations", n)

	return nil
}

func (d database) NewContext(_ context.Context) (db.Context, error) {
	return newContext(d.db), nil
}

func (d database) QueryRaw(ctx context.Context, sql string, args ...interface{}) (*sql.Rows, error) {
	return d.db.QueryContext(ctx, sql, args...)
}
