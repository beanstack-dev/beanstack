package sqlite

import (
	"beanstack/internal/agent/repositories"

	"github.com/google/uuid"
)

type sqliteBase struct {
	id      string
	version int
}

func mapBase(entity repositories.Base) sqliteBase {
	version := 0
	if entity.GetVersion() != nil {
		version = entity.GetVersion().(int)
	}

	return sqliteBase{
		id:      entity.GetID().String(),
		version: version,
	}
}

func (b *sqliteBase) MapBase() repositories.Base {
	return repositories.NewBaseFromDB(
		uuid.MustParse(b.id),
		b.version,
	)
}
