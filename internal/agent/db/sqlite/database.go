package sqlite

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/utils/logging"
	"context"
	"database/sql"
	"embed"
	"fmt"

	_ "github.com/mattn/go-sqlite3"
	"github.com/rubenv/sql-migrate"
)

//go:embed migrations/*
var migrations embed.FS

type database struct {
	db *sql.DB
}

func NewSqliteDatabase() (db.Database, error) {
	dbConnection, err := sql.Open("sqlite3", "./beanstack.db")
	if err != nil {
		return nil, fmt.Errorf("opening sqlite db: %w", err)
	}

	return &database{
		db: dbConnection,
	}, nil
}

func (d database) Migrate(_ context.Context) error {
	migrationSource := migrate.EmbedFileSystemMigrationSource{
		FileSystem: migrations,
		Root:       "migrations",
	}

	logging.Logger.Infof("applying migrations...")

	n, err := migrate.Exec(d.db, "postgres", migrationSource, migrate.Up)
	if err != nil {
		return fmt.Errorf("failed to apply migrations: %v", err)
	}

	logging.Logger.Infof("applied %d migrations", n)
	return nil
}

func (d database) Tx(_ context.Context) (db.Transaction, error) {
	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}

	return newTransaction(tx), nil
}
