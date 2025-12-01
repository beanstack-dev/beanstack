package sqlite

import (
	"beanstack/internal/agent/repositories"

	"github.com/google/uuid"
)

type sqliteBase struct {
	id string
}

func mapBase(entity repositories.Base) sqliteBase {
	return sqliteBase{
		id: entity.GetId().String(),
	}
}

func (b *sqliteBase) MapBase() repositories.Base {
	return repositories.NewBaseFromDB(
		uuid.MustParse(b.id),
	)
}
