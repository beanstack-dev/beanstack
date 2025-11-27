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

func (b *Base) GetId() uuid.UUID {
	return b.id
}
