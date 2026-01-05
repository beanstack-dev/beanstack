package rqlite

import (
	"beanstack/internal/controlplane/repositories"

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

func mapBase(b repositories.Base) base {
	return base{
		id:      b.GetId().String(),
		version: mapVersion(b.GetVersion()),
	}
}

func (b base) MapBase() repositories.Base {
	return repositories.NewBaseFromDB(
		uuid.MustParse(b.id),
		b.version,
	)
}
