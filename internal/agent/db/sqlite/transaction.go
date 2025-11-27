package sqlite

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/agent/repositories/sqlite"
	"database/sql"
	"errors"
	"fmt"
)

type transaction struct {
	tx *sql.Tx

	instances repositories.InstanceRepository
}

func newTransaction(tx *sql.Tx) db.Transaction {
	return &transaction{
		tx: tx,
	}
}

func (t *transaction) Instances() repositories.InstanceRepository {
	if t.instances == nil {
		t.instances = sqlite.NewSqliteInstanceRepository()
	}

	return t.instances
}

func (t *transaction) Commit() error {
	if t.tx == nil {
		return nil
	}

	err := t.tx.Commit()
	if err != nil {
		err = t.tx.Rollback()
		switch {
		case errors.Is(err, sql.ErrTxDone):
			return nil

		default:
			return fmt.Errorf("closing db transaction: %w", err)
		}
	}

	return nil
}

func (t *transaction) Rollback() error {
	err := t.tx.Rollback()
	if err != nil {
		return fmt.Errorf("rolling back db transaction: %w", err)
	}

	return nil
}
