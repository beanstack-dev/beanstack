package sqlite

import (
	"beanstack/internal/agent/models"

	"github.com/google/uuid"
)

type sqliteBase struct {
	id      string
	version int
}

func mapBase(entity models.Base) sqliteBase {
	version := 0
	if entity.GetVersion() != nil {
		version = entity.GetVersion().(int)
	}

	return sqliteBase{
		id:      entity.GetID().String(),
		version: version,
	}
}

func (b *sqliteBase) MapBase() models.Base {
	return models.NewBaseFromDB(
		uuid.MustParse(b.id),
		b.version,
	)
}
