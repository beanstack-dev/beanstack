package rqlite

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func migratedSchema(t *testing.T) (*sql.DB, string) {
	t.Helper()

	database, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	require.NoError(t, err, "opening sqlite")
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)

	entries, err := fs.ReadDir(migrations, "migrations")
	require.NoError(t, err, "reading migrations")

	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	sort.Strings(names)

	var all strings.Builder

	for _, name := range names {
		content, err := fs.ReadFile(migrations, "migrations/"+name)
		require.NoError(t, err, "reading %s", name)

		_, err = database.Exec(string(content))
		require.NoError(t, err, "applying %s", name)

		all.Write(content)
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

func TestEveryForeignKeyIsNamedTriggeredAndMapped(t *testing.T) {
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

func TestEveryUniqueIsNamedAndMapped(t *testing.T) {
	t.Parallel()

	// arrange
	database, migrationText := migratedSchema(t)

	// act
	tables := queryStrings(t, database, "select name from sqlite_master where type = 'table' and name not like 'sqlite_%' order by name")

	// assert
	for _, table := range tables {
		tableName := table[0]

		for _, index := range queryStrings(t, database, `select name, origin from pragma_index_list(?) where "unique" = 1 and origin <> 'pk'`, tableName) {
			var qualified []string
			for _, column := range queryStrings(t, database, "select name from pragma_index_info(?) order by seqno", index[0]) {
				qualified = append(qualified, tableName+"."+column[0])
			}

			name := db.ParseConstraintViolation("UNIQUE constraint failed: " + strings.Join(qualified, ", ")).Name

			declared := strings.Contains(migrationText, "constraint "+name+" unique") || strings.Contains(migrationText, "create unique index "+name)
			assert.True(t, declared, "%s: unique on %v is not declared as %s", tableName, qualified, name)

			mapped := uniqueError(name)
			assert.Error(t, mapped, "%s: constraint %s maps to no domain error", tableName, name)
			assert.False(t, errors.Is(mapped, errUnmappedConstraint),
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

func TestConstraintErrorAnswersAStillReferencedParentWithItsInUseError(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		table string
		want  error
	}{
		"a node":            {"nodes", models.ErrNodeInUse},
		"an instance":       {"instances", models.ErrInstanceInUse},
		"a network":         {"networks", models.ErrNetworkInUse},
		"a network adapter": {"network_adapters", models.ErrNetworkAdapterInUse},
		"a pool":            {"pools", models.ErrPoolInUse},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			err := constraintError(db.ConstraintViolation{Kind: db.ConstraintReferenced}, c.table)

			// assert
			assert.ErrorIs(t, err, c.want)
		})
	}
}

func TestConstraintErrorAnswersAStillReferencedTableWithoutAnInUseErrorAsUnmapped(t *testing.T) {
	t.Parallel()

	// act
	err := constraintError(db.ConstraintViolation{Kind: db.ConstraintReferenced}, "images")

	// assert
	assert.ErrorIs(t, err, errUnmappedConstraint)
}

func TestConstraintErrorAnswersALostOptimisticLockAsAConcurrentUpdate(t *testing.T) {
	t.Parallel()

	// act
	err := constraintError(db.ConstraintViolation{Kind: db.ConstraintOptimisticLock}, "pools")

	// assert
	assert.ErrorIs(t, err, models.ErrConcurrentUpdate)
}
