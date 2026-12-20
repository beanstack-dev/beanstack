//go:build integration

package integrationtest

import (
	"beanstack/internal/controlplane/db/rqlite"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

var internalTables = []string{"migrations", "leader_lock"}

type Database struct {
	address string
	command *exec.Cmd
	client  *rqlitehttp.Client
	tables  []string
}

func StartDatabase(ctx context.Context, directory string) (*Database, error) {
	httpAddress, err := freeAddress()
	if err != nil {
		return nil, err
	}

	raftAddress, err := freeAddress()
	if err != nil {
		return nil, err
	}

	logFile, err := os.Create(filepath.Join(directory, "rqlite.log")) //nolint:gosec // a temporary directory the test framework created
	if err != nil {
		return nil, fmt.Errorf("creating rqlite log: %w", err)
	}

	command := exec.Command("rqlited", "-fk", "-http-addr", httpAddress, "-raft-addr", raftAddress, filepath.Join(directory, "rqlite")) //nolint:gosec // addresses and directory chosen by the harness itself
	command.Stdout = logFile
	command.Stderr = logFile

	err = command.Start()
	if err != nil {
		return nil, fmt.Errorf("starting rqlited: %w", err)
	}

	database := &Database{
		address: "http://" + httpAddress,
		command: command,
	}

	err = database.prepare(ctx)
	if err != nil {
		return nil, errors.Join(err, database.Stop())
	}

	return database, nil
}

func (d *Database) Address() string {
	return d.address
}

func (d *Database) Reset(ctx context.Context) error {
	statements := []string{"pragma defer_foreign_keys = on"}
	for _, table := range d.tables {
		statements = append(statements, "delete from "+table)
	}

	response, err := d.client.Execute(ctx, rqlitehttp.NewSQLStatementsFromStrings(statements), &rqlitehttp.ExecuteOptions{Transaction: true})
	if err != nil {
		return fmt.Errorf("clearing tables: %w", err)
	}

	for i, result := range response.Results {
		if result.Error != "" {
			return fmt.Errorf("clearing tables, %q: %s", statements[i], result.Error)
		}
	}

	return nil
}

func (d *Database) Stop() error {
	err := d.command.Process.Signal(syscall.SIGTERM)
	if err != nil {
		return fmt.Errorf("stopping rqlited: %w", err)
	}

	_ = d.command.Wait()

	return nil
}

func (d *Database) prepare(ctx context.Context) error {
	client, err := rqlitehttp.NewClient(d.address, nil)
	if err != nil {
		return fmt.Errorf("creating rqlite client: %w", err)
	}

	d.client = client

	err = d.waitUntilReady(ctx)
	if err != nil {
		return err
	}

	database, err := rqlite.NewRqliteDatabase(d.address)
	if err != nil {
		return fmt.Errorf("connecting: %w", err)
	}

	err = database.Migrate(ctx)
	if err != nil {
		return fmt.Errorf("migrating: %w", err)
	}

	d.tables, err = d.applicationTables(ctx)
	if err != nil {
		return err
	}

	return d.ensureEmpty(ctx)
}

func (d *Database) waitUntilReady(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	for {
		_, err := d.client.Ready(ctx, nil)
		if err == nil {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("rqlited did not become ready: %w", err)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (d *Database) applicationTables(ctx context.Context) ([]string, error) {
	rows, err := d.query(ctx, "select name from sqlite_master where type = 'table' and name not like 'sqlite_%'")
	if err != nil {
		return nil, err
	}

	var tables []string

	for _, row := range rows {
		name, ok := row[0].(string)
		if !ok {
			return nil, fmt.Errorf("unexpected table name %v", row[0])
		}

		if slices.Contains(internalTables, name) {
			continue
		}

		tables = append(tables, name)
	}

	references, err := d.references(ctx)
	if err != nil {
		return nil, err
	}

	return childrenFirst(tables, references)
}

func (d *Database) references(ctx context.Context) (map[string][]string, error) {
	rows, err := d.query(ctx, `select m.name, f."table" from sqlite_master m, pragma_foreign_key_list(m.name) f where m.type = 'table'`)
	if err != nil {
		return nil, err
	}

	references := map[string][]string{}

	for _, row := range rows {
		child, childOK := row[0].(string)
		parent, parentOK := row[1].(string)

		if !childOK || !parentOK {
			return nil, fmt.Errorf("unexpected foreign key %v", row)
		}

		references[child] = append(references[child], parent)
	}

	return references, nil
}

func childrenFirst(tables []string, references map[string][]string) ([]string, error) {
	remaining := slices.Clone(tables)
	ordered := make([]string, 0, len(tables))

	for len(remaining) > 0 {
		var next []string

		for _, table := range remaining {
			if !isReferencedByAny(table, remaining, references) {
				ordered = append(ordered, table)

				continue
			}

			next = append(next, table)
		}

		if len(next) == len(remaining) {
			return nil, fmt.Errorf("tables reference each other in a cycle: %s", strings.Join(next, ", "))
		}

		remaining = next
	}

	return ordered, nil
}

func isReferencedByAny(table string, others []string, references map[string][]string) bool {
	for _, other := range others {
		if other != table && slices.Contains(references[other], table) {
			return true
		}
	}

	return false
}

func (d *Database) ensureEmpty(ctx context.Context) error {
	counts := make([]string, 0, len(d.tables))
	for _, table := range d.tables {
		counts = append(counts, fmt.Sprintf("(select count(*) from %s)", table))
	}

	rows, err := d.query(ctx, "select "+strings.Join(counts, ", "))
	if err != nil {
		return err
	}

	var filled []string

	for i, table := range d.tables {
		count, ok := rows[0][i].(json.Number)
		if !ok {
			return fmt.Errorf("unexpected count %v for table %s", rows[0][i], table)
		}

		if count != "0" {
			filled = append(filled, table)
		}
	}

	if len(filled) > 0 {
		return fmt.Errorf("migrations left rows in tables a reset would clear: %s", strings.Join(filled, ", "))
	}

	return nil
}

func (d *Database) query(ctx context.Context, statement string) ([][]any, error) {
	response, err := d.client.QuerySingle(ctx, statement)
	if err != nil {
		return nil, fmt.Errorf("querying %q: %w", statement, err)
	}

	results := response.GetQueryResults()
	if len(results) != 1 {
		return nil, fmt.Errorf("querying %q: expected one result, got %d", statement, len(results))
	}

	if results[0].Error != "" {
		return nil, fmt.Errorf("querying %q: %s", statement, results[0].Error)
	}

	return results[0].Values, nil
}

func freeAddress() (string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("finding a free port: %w", err)
	}

	address := listener.Addr().String()

	err = listener.Close()
	if err != nil {
		return "", fmt.Errorf("releasing port: %w", err)
	}

	return address, nil
}
