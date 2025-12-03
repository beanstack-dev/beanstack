package rqlite

import (
	"beanstack/internal/controlplane/repositories"

	"github.com/google/uuid"
)

type base struct {
	id      string
	version int
}

func mapBase(b repositories.Base) base {
	version := 0
	if b.GetVersion() != nil {
		version = b.GetVersion().(int)
	}

	return base{
		id:      b.GetId().String(),
		version: version,
	}
}

func (b base) MapBase() repositories.Base {
	return repositories.NewBaseFromDB(
		uuid.MustParse(b.id),
		b.version,
	)
}
