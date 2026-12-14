package rqlite

import (
	"beanstack/internal/controlplane/models"

	"github.com/google/uuid"
)

type base struct {
	id      string
	version int
}

func mapVersion(version any) int {
	if version != nil {
		result, ok := version.(int)
		if !ok {
			panic("version is not an int")
		}

		return result
	}

	return 0
}

func mapBase(b models.Base) base {
	return base{
		id:      b.GetID().String(),
		version: mapVersion(b.GetVersion()),
	}
}

func (b base) MapBase() models.Base {
	return models.NewBaseFromDB(
		uuid.MustParse(b.id),
		b.version,
	)
}
