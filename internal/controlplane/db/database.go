package db

import "context"

type Database interface {
	Migrate(ctx context.Context) error
	Tx(ctx context.Context) (Transaction, error)
}
