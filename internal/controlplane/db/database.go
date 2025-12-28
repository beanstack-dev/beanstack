package db

import "context"

type Database interface {
	Migrate(ctx context.Context) error
	NewContext(ctx context.Context) (Context, error)
}
