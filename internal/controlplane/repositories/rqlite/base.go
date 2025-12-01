package rqlite

import (
	"beanstack/internal/controlplane/repositories"

	"github.com/google/uuid"
)

type base struct {
	id uuid.UUID
}

func mapBase(repositories.Base) base {
	return base{
		id: uuid.New(),
	}
}

func (b base) MapBase() repositories.Base {
	return repositories.NewBaseFromDB(
		b.id,
	)
}
