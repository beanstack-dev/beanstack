package rqlite

import (
	"beanstack/internal/controlplane/db"

	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type transaction struct {
	client *rqlitehttp.Client
}

func newTransaction(client *rqlitehttp.Client) db.Transaction {
	return &transaction{
		client: client,
	}
}

func (t *transaction) Commit() error {
	// TODO: save all changes
	return nil
}

func (t *transaction) Rollback() error {
	return nil
}
