package repositories

import (
	"errors"

	"github.com/google/uuid"
)

type Base struct {
	id      uuid.UUID
	version any
}

func NewBase() Base {
	return Base{
		id:      uuid.New(),
		version: nil,
	}
}

func NewBaseWithID(id uuid.UUID) Base {
	return Base{
		id:      id,
		version: nil,
	}
}

func NewBaseFromDB(id uuid.UUID, version any) Base {
	return Base{
		id:      id,
		version: version,
	}
}

func (b *Base) GetID() uuid.UUID {
	return b.id
}

func (b *Base) GetVersion() any {
	return b.version
}

// SetVersion is used to update the version of the model.
// This is used to prevent concurrent updates.
// This function should only be called by the repositories.
func (b *Base) SetVersion(version any) {
	b.version = version
}

var ErrConcurrentUpdate = errors.New("concurrent update")
