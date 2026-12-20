package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	migrate "github.com/rubenv/sql-migrate"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func migratedSchema(t *testing.T) (*sql.DB, string) {
	t.Helper()

	database, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	require.NoError(t, err, "opening sqlite")
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)

	source := migrate.EmbedFileSystemMigrationSource{FileSystem: migrations, Root: "migrations"}

	found, err := source.FindMigrations()
	require.NoError(t, err, "reading migrations")

	var all strings.Builder

	for _, migration := range found {
		for _, statement := range migration.Up {
			_, err = database.Exec(statement)
			require.NoError(t, err, "applying %s", migration.Id)

			all.WriteString(statement)
			all.WriteString("\n")
		}
	}

	return database, all.String()
}

func queryStrings(t *testing.T, database *sql.DB, query string, args ...any) [][]string {
	t.Helper()

	rows, err := database.Query(query, args...)
	require.NoError(t, err, query)

	defer func() { _ = rows.Close() }()

	columns, err := rows.Columns()
	require.NoError(t, err, query)

	var result [][]string

	for rows.Next() {
		values := make([]sql.NullString, len(columns))

		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}

		err = rows.Scan(pointers...)
		require.NoError(t, err, query)

		row := make([]string, len(columns))
		for i, value := range values {
			row[i] = value.String
		}

		result = append(result, row)
	}

	return result
}

func TestEveryForeignKeyIsNamedAndTriggered(t *testing.T) {
	t.Parallel()

	// arrange
	database, migrationText := migratedSchema(t)

	// act
	tables := queryStrings(t, database, "select name from sqlite_master where type = 'table' and name not like 'sqlite_%' order by name")

	// assert
	for _, table := range tables {
		tableName := table[0]

		for _, foreignKey := range queryStrings(t, database, `select "from" from pragma_foreign_key_list(?)`, tableName) {
			name := fmt.Sprintf("fk_%s_%s", tableName, foreignKey[0])
			message := fmt.Sprintf("'missing reference: %s'", name)

			assert.True(t, strings.Contains(migrationText, "constraint "+name+" foreign key"),
				"%s: foreign key on %s is not declared as constraint %s", tableName, foreignKey[0], name)

			for _, trigger := range []string{tableName + "_references_insert", tableName + "_references_update"} {
				body := queryStrings(t, database, "select sql from sqlite_master where type = 'trigger' and name = ?", trigger)
				assert.True(t, len(body) > 0 && strings.Contains(body[0][0], message),
					"%s: trigger %s does not raise %s", tableName, trigger, message)
			}

			assert.False(t, errors.Is(foreignKeyError(name), errUnmappedConstraint),
				"%s: constraint %s has no domain error in foreignKeyError", tableName, name)
		}
	}
}

func TestEveryUniqueIsNamedAfterItsTableAndColumns(t *testing.T) {
	t.Parallel()

	// arrange
	database, migrationText := migratedSchema(t)

	// act
	tables := queryStrings(t, database, "select name from sqlite_master where type = 'table' and name not like 'sqlite_%' order by name")

	// assert
	for _, table := range tables {
		tableName := table[0]

		for _, index := range queryStrings(t, database, `select name from pragma_index_list(?) where "unique" = 1 and origin <> 'pk'`, tableName) {
			var columns []string
			for _, column := range queryStrings(t, database, "select name from pragma_index_info(?) order by seqno", index[0]) {
				columns = append(columns, column[0])
			}

			name := "uq_" + tableName + "_" + strings.Join(columns, "_")

			declared := strings.Contains(migrationText, "constraint "+name+" unique") || strings.Contains(migrationText, "create unique index "+name)
			assert.True(t, declared, "%s: unique on %v is not declared as %s", tableName, columns, name)

			assert.False(t, errors.Is(uniqueError(name), errUnmappedConstraint),
				"%s: constraint %s is not listed in uniqueError", tableName, name)
		}
	}
}

func TestEveryParentThatBlocksADeleteIsMapped(t *testing.T) {
	t.Parallel()

	// arrange
	database, _ := migratedSchema(t)

	// act
	tables := queryStrings(t, database, "select name from sqlite_master where type = 'table' and name not like 'sqlite_%' order by name")

	// assert
	for _, table := range tables {
		tableName := table[0]

		for _, foreignKey := range queryStrings(t, database, `select "table", "from" from pragma_foreign_key_list(?) where on_delete = 'NO ACTION'`, tableName) {
			assert.False(t, errors.Is(referencedError(foreignKey[0]), errUnmappedConstraint),
				"%s: deleting from %s is blocked by %s.%s but has no domain error in referencedError", foreignKey[0], foreignKey[0], tableName, foreignKey[1])
		}
	}
}

func TestAnAdapterOfAMissingInstanceNamesItsMissingReference(t *testing.T) {
	t.Parallel()

	// arrange
	database, _ := migratedSchema(t)

	_, err := database.Exec(`insert into networks (id, version, kind, details, nat_enabled, subnet, ipam_mode, dns_mode, dns_nameservers, config_version) values ('n', 0, '', '', 0, '', '', '', '', 0)`)
	require.NoError(t, err)

	// act
	_, err = database.Exec(`insert into network_adapters (id, version, vm_id, network_id, adapter_key, mac_address, fixed_addresses, floating_addresses, config_version) values ('a', 0, 'missing', 'n', 'k', 'm', '', '', 0)`)

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing reference: fk_network_adapters_vm_id")
}
