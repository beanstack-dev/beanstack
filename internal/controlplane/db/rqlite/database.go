package rqlite

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/utils/logging"
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"

	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

//go:embed migrations/*
var migrations embed.FS

type database struct {
	client *rqlitehttp.Client
}

func NewRqliteDatabase(address string) (db.Database, error) {
	client, err := rqlitehttp.NewClient(address, nil)
	if err != nil {
		return nil, fmt.Errorf("connecting to rqlite db: %w", err)
	}

	return &database{
		client: client,
	}, nil
}

type migrationScript struct {
	path string
	sql  string
}

func (d database) Migrate(ctx context.Context) error {
	logging.Logger.Infof("applying migrations...")

	var n = 0
	createMigrationsTableSql := `
		create table if not exists migrations (
		    name text not null primary key
		);
	`
	_, err := d.client.ExecuteSingle(ctx, createMigrationsTableSql)
	if err != nil {
		return fmt.Errorf("failed to create migrations table: %w", err)
	}

	selectExistingMigrationsSql := `
		select name from migrations;
	`

	existingMigrations, err := d.client.QuerySingle(ctx, selectExistingMigrationsSql)
	if err != nil {
		return fmt.Errorf("failed to query existing migrations: %w", err)
	}

	existingMigrationsMap := make(map[string]bool)

	for _, res := range existingMigrations.GetQueryResults() {
		for _, value := range res.Values {
			name, ok := value[0].(string)
			if !ok {
				return fmt.Errorf("failed to parse migration name from result: %v", value)
			}

			existingMigrationsMap[name] = true
		}
	}

	migrationScripts := make([]migrationScript, 0)

	dirEntries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return fmt.Errorf("failed to read migrations dir: %w", err)
	}

	for _, dirEntry := range dirEntries {
		if dirEntry.IsDir() {
			continue
		}

		migrationSql, err := fs.ReadFile(migrations, fmt.Sprintf("migrations/%s", dirEntry.Name()))
		if err != nil {
			return fmt.Errorf("failed to read migration file: %w", err)
		}

		migrationScripts = append(migrationScripts, migrationScript{
			path: dirEntry.Name(),
			sql:  string(migrationSql),
		})
	}

	sort.Slice(migrationScripts, func(i, j int) bool {
		return migrationScripts[i].path < migrationScripts[j].path
	})

	for _, migration := range migrationScripts {
		if existingMigrationsMap[migration.path] {
			continue
		}

		var statements []*rqlitehttp.SQLStatement
		statements = append(statements, &rqlitehttp.SQLStatement{SQL: fmt.Sprintf("insert into migrations values ('%s')", migration.path)})
		statements = append(statements, &rqlitehttp.SQLStatement{SQL: migration.sql})

		_, err := d.client.Execute(ctx, statements, &rqlitehttp.ExecuteOptions{
			Transaction: true,
		})
		if err != nil {
			return fmt.Errorf("failed to apply migration %s: %w", migration.path, err)
		}

		n++
	}

	logging.Logger.Infof("applied %d migrations", n)
	return nil
}

func (d database) Tx(_ context.Context) (db.Transaction, error) {
	return newTransaction(d.client), nil
}
