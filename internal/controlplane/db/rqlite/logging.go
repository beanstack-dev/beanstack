package rqlite

import (
	"beanstack/internal/shared/logging"
	"context"

	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type LoggingFacade struct {
	client *rqlitehttp.Client
}

func NewLoggingFacade(client *rqlitehttp.Client) *LoggingFacade {
	return &LoggingFacade{
		client: client,
	}
}

func (l *LoggingFacade) QuerySingle(ctx context.Context, query string, args ...any) (*rqlitehttp.QueryResponse, error) {
	logger := logging.FromContext(ctx)
	logger.Debugf("executing query: %s", query)

	return l.client.QuerySingle(ctx, query, args...)
}
