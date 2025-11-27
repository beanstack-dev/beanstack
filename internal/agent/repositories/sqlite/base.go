package sqlite

import (
	"beanstack/internal/agent/repositories"

	"github.com/google/uuid"
)

type sqliteBase struct {
	id uuid.UUID
}

func (b *sqliteBase) MapBase() repositories.Base {
	return repositories.NewBaseFromDB(
		b.id,
	)
}
