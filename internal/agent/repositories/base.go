package repositories

import "github.com/google/uuid"

type Base struct {
	id uuid.UUID
}

func NewBase() Base {
	return Base{
		id: uuid.New(),
	}
}

func NewBaseFromDB(id uuid.UUID) Base {
	return Base{
		id: id,
	}
}

func (b *Base) GetId() uuid.UUID {
	return b.id
}
