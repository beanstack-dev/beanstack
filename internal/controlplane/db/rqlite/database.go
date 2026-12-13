package rqlite

import (
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/shared/logging"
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
	logging.Logger.Infof("connecting to rqlite db at %s", address)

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

func (d *database) Migrate(ctx context.Context) error {
	logging.FromContext(ctx).Infof("applying migrations...")

	n := 0
	createMigrationsTableSQL := `
		create table if not exists migrations (
		    name text not null primary key
		);
	`

	_, err := d.client.ExecuteSingle(ctx, createMigrationsTableSQL)
	if err != nil {
		return fmt.Errorf("failed to create migrations table: %w", err)
	}

	selectExistingMigrationsSQL := `
		select name from migrations;
	`

	existingMigrations, err := d.client.QuerySingle(ctx, selectExistingMigrationsSQL)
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

		migrationSQL, err := fs.ReadFile(migrations, fmt.Sprintf("migrations/%s", dirEntry.Name()))
		if err != nil {
			return fmt.Errorf("failed to read migration file: %w", err)
		}

		migrationScripts = append(migrationScripts, migrationScript{
			path: dirEntry.Name(),
			sql:  string(migrationSQL),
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

	logging.FromContext(ctx).Infof("applied %d migrations", n)

	return nil
}

func (d *database) NewContext(_ context.Context) (db.Context, error) {
	return newContext(d.client), nil
}

func (d *database) InitLeaderLock(ctx context.Context) error {
	leaderLockTableStmt, err := rqlitehttp.NewSQLStatement(
		`
		create table if not exists leader_lock (
			id integer primary key check(id = 1),
			owner text,
			expires text
		);
		`,
	)
	if err != nil {
		return fmt.Errorf("failed to create leader lock table statement: %w", err)
	}

	_, err = d.client.Execute(ctx, []*rqlitehttp.SQLStatement{leaderLockTableStmt}, nil)
	if err != nil {
		return fmt.Errorf("failed to ensure leader lock table: %w", err)
	}

	initialLeaderLockEntryStmt, err := rqlitehttp.NewSQLStatement(
		`
		insert into leader_lock (id, owner, expires) values (1, null, unixepoch()) on conflict do nothing;
		`,
	)
	if err != nil {
		return fmt.Errorf("failed to create initial leader lock entry statement: %w", err)
	}

	_, err = d.client.Execute(ctx, []*rqlitehttp.SQLStatement{initialLeaderLockEntryStmt}, nil)
	if err != nil {
		return fmt.Errorf("failed to ensure initial leader lock entry: %w", err)
	}

	return nil
}

func (d *database) TryBecomeLeader(ctx context.Context, id string) (bool, error) {
	leaderStmt, err := rqlitehttp.NewSQLStatement(
		`
			update leader_lock set owner = ?, expires = unixepoch() + 30 where id = 1 and expires < unixepoch();
		`,
		id,
	)
	if err != nil {
		return false, fmt.Errorf("failed to create leader lock update statement: %w", err)
	}

	response, err := d.client.Execute(ctx, []*rqlitehttp.SQLStatement{leaderStmt}, nil)
	if err != nil {
		return false, fmt.Errorf("updating leader lock: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return false, fmt.Errorf("updating leader lock: %s", message)
	}

	results := response.Results
	if len(results) == 0 {
		return false, fmt.Errorf("updating leader lock: no results")
	}

	rowsAffected := results[0].RowsAffected
	if rowsAffected == 0 {
		return false, nil
	}

	return true, nil
}

func (d *database) TryRemainLeader(ctx context.Context, id string) (bool, error) {
	leaderStmt, err := rqlitehttp.NewSQLStatement(
		`
			update leader_lock set expires = unixepoch() + 30 where id = 1 and owner = ?;
		`,
		id,
		id,
	)
	if err != nil {
		return false, fmt.Errorf("creating leader lock update statement: %w", err)
	}

	response, err := d.client.Execute(ctx, []*rqlitehttp.SQLStatement{leaderStmt}, nil)
	if err != nil {
		return false, fmt.Errorf("updating leader lock: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return false, fmt.Errorf("updating leader lock: %s", message)
	}

	results := response.Results
	if len(results) == 0 {
		return false, fmt.Errorf("updating leader lock: no results")
	}

	rowsAffected := results[0].RowsAffected
	if rowsAffected == 0 {
		return false, nil
	}

	return true, nil
}

func (d *database) RawSQL(ctx context.Context, query string, args ...interface{}) (*types.SqlResult, error) {
	response, err := d.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("executing sql statement: %w", err)
	}

	hasError, _, s := response.HasError()
	if hasError {
		return &types.SqlResult{
			Result: &types.SqlResult_Error{
				Error: &types.SqlResultError{
					Message: s,
				},
			},
		}, nil
	}

	queryResults := response.GetQueryResults()
	if len(queryResults) == 0 {
		return &types.SqlResult{
			Result: &types.SqlResult_Success{
				Success: &types.SqlResultSuccess{},
			},
		}, nil
	}

	queryResult := queryResults[0]

	rows := make([]*types.SqlRow, 0, len(queryResult.Values))
	for _, values := range queryResult.Values {
		stringValues := make([]string, len(values))

		for i, value := range values {
			stringValues[i] = stringify(value)
		}

		rows = append(rows, &types.SqlRow{
			Row: stringValues,
		})
	}

	result := &types.SqlResult{
		Result: &types.SqlResult_Success{
			Success: &types.SqlResultSuccess{
				Columns: queryResult.Columns,
				Rows:    rows,
			},
		},
	}

	return result, nil
}

func stringify(v interface{}) string {
	if v == nil {
		return "NULL"
	}

	switch t := v.(type) {
	case []byte:
		return string(t)
	default:
		return fmt.Sprint(t)
	}
}
