package rqlite

import (
	"beanstack/internal/controlplane/repositories"

	"github.com/google/uuid"
)

type base struct {
	id string
}

func mapBase(b repositories.Base) base {
	return base{
		id: b.GetId().String(),
	}
}

func (b base) MapBase() repositories.Base {
	return repositories.NewBaseFromDB(
		uuid.MustParse(b.id),
	)
}
