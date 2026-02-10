package db

import (
	"context"
)

type Factory interface {
	NewContext(ctx context.Context) (Context, error)
	GetDatabase() Database
}

type factory struct {
	db Database
}

func NewFactory(db Database) Factory {
	return &factory{
		db: db,
	}
}

func (s *factory) NewContext(ctx context.Context) (Context, error) {
	return s.db.NewContext(ctx)
}

func (s *factory) GetDatabase() Database {
	return s.db
}
