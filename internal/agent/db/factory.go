package db

import (
	"context"
)

type Factory interface {
	NewDbContext(ctx context.Context) (Context, error)
	GetDatabase() Database
}

type factory struct {
	db Database
}

func NewDbFactory(db Database) Factory {
	return &factory{
		db: db,
	}
}

func (s *factory) NewDbContext(ctx context.Context) (Context, error) {
	return s.db.NewContext(ctx)
}

func (s *factory) GetDatabase() Database {
	return s.db
}
