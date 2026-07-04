package sqlite

import (
	"beanstack/internal/shared/logging"
	"context"
	"database/sql"
)

type LoggingFacade struct {
	db *sql.DB
}

func NewLoggingFacade(db *sql.DB) *LoggingFacade {
	return &LoggingFacade{
		db: db,
	}
}

func (l *LoggingFacade) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	logger := logging.FromContext(ctx)
	logger.Debugf("Executing query: %s", query)

	return l.db.QueryRowContext(ctx, query, args...)
}

func (l *LoggingFacade) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	logger := logging.FromContext(ctx)
	logger.Debugf("Executing query: %s", query)

	return l.db.QueryContext(ctx, query, args...)
}
