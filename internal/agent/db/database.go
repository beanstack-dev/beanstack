package db

import (
	"context"
	"database/sql"
)

type Database interface {
	Migrate(ctx context.Context) error
	NewContext(ctx context.Context) (Context, error)
	QueryRaw(ctx context.Context, sql string, args ...interface{}) (*sql.Rows, error)
}
