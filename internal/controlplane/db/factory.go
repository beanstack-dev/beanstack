package db

import (
	"beanstack/internal/utils/logging"
	"context"
	"fmt"
)

type Factory interface {
	GetTransaction(ctx context.Context) (Transaction, error)
	Close(ctx context.Context) error
}

type factory struct {
	db Database
	tx Transaction
}

func NewDbFactory(db Database) Factory {
	return &factory{
		db: db,
		tx: nil,
	}
}

func (s *factory) GetTransaction(ctx context.Context) (Transaction, error) {
	if s.tx == nil {
		tx, err := s.db.Tx(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to get transaction: %w", err)
		}
		s.tx = tx
	}
	return s.tx, nil
}

func (s *factory) Close(ctx context.Context) error {
	if s.tx != nil {
		err := s.tx.Commit(ctx)

		if err != nil {
			logging.Logger.Errorf("failed to commit transaction: %s", err.Error())

			err = s.tx.Rollback()
			if err != nil {
				return fmt.Errorf("failed to rollback transaction: %w", err)
			}

			return fmt.Errorf("failed to commit transaction: %w", err)
		}
	}

	return nil
}
