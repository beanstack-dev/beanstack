package rqlite

import (
	"context"

	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type DbFacade interface {
	QuerySingle(ctx context.Context, query string, args ...any) (*rqlitehttp.QueryResponse, error)
}
