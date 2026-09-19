package rqlite

import (
	"beanstack/internal/controlplane/db"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func migratedSchema(t *testing.T) (*sql.DB, string) {
	database, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatalf("opening sqlite: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)

	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		t.Fatalf("reading migrations: %v", err)
	}

	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	var all strings.Builder
	for _, name := range names {
		content, err := fs.ReadFile(migrations, "migrations/"+name)
		if err != nil {
			t.Fatalf("reading %s: %v", name, err)
		}

		_, err = database.Exec(string(content))
		if err != nil {
			t.Fatalf("applying %s: %v", name, err)
		}

		all.Write(content)
	}

	return database, all.String()
}

func queryStrings(t *testing.T, database *sql.DB, query string, args ...any) [][]string {
	rows, err := database.Query(query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() { _ = rows.Close() }()

	columns, err := rows.Columns()
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}

	var result [][]string
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}

		err = rows.Scan(pointers...)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}

		row := make([]string, len(columns))
		for i, value := range values {
			row[i] = value.String
		}
		result = append(result, row)
	}

	return result
}

func TestEveryForeignKeyIsNamedTriggeredAndMapped(t *testing.T) {
	database, migrationText := migratedSchema(t)

	tables := queryStrings(t, database, "select name from sqlite_master where type = 'table' and name not like 'sqlite_%' order by name")

	for _, table := range tables {
		tableName := table[0]

		for _, foreignKey := range queryStrings(t, database, `select "from" from pragma_foreign_key_list(?)`, tableName) {
			name := fmt.Sprintf("fk_%s_%s", tableName, foreignKey[0])
			message := fmt.Sprintf("'missing reference: %s'", name)

			if !strings.Contains(migrationText, "constraint "+name+" foreign key") {
				t.Errorf("%s: foreign key on %s is not declared as constraint %s", tableName, foreignKey[0], name)
			}

			for _, trigger := range []string{tableName + "_references_insert", tableName + "_references_update"} {
				body := queryStrings(t, database, "select sql from sqlite_master where type = 'trigger' and name = ?", trigger)
				if len(body) == 0 || !strings.Contains(body[0][0], message) {
					t.Errorf("%s: trigger %s does not raise %s", tableName, trigger, message)
				}
			}

			if errors.Is(foreignKeyError(name), errUnmappedConstraint) {
				t.Errorf("%s: constraint %s has no domain error in foreignKeyError", tableName, name)
			}
		}
	}
}

func TestEveryUniqueIsNamedAndMapped(t *testing.T) {
	database, migrationText := migratedSchema(t)

	tables := queryStrings(t, database, "select name from sqlite_master where type = 'table' and name not like 'sqlite_%' order by name")

	for _, table := range tables {
		tableName := table[0]

		for _, index := range queryStrings(t, database, `select name, origin from pragma_index_list(?) where "unique" = 1 and origin <> 'pk'`, tableName) {
			var qualified []string
			for _, column := range queryStrings(t, database, "select name from pragma_index_info(?) order by seqno", index[0]) {
				qualified = append(qualified, tableName+"."+column[0])
			}

			name := db.ParseConstraintViolation("UNIQUE constraint failed: " + strings.Join(qualified, ", ")).Name

			declared := strings.Contains(migrationText, "constraint "+name+" unique") || strings.Contains(migrationText, "create unique index "+name)
			if !declared {
				t.Errorf("%s: unique on %v is not declared as %s", tableName, qualified, name)
			}

			if errors.Is(uniqueError(name), errUnmappedConstraint) {
				t.Errorf("%s: constraint %s is not listed in uniqueError", tableName, name)
			}
		}
	}
}
