package models

import (
	"errors"

	"github.com/google/uuid"
)

type JoinedNode struct {
	id uuid.UUID
}

func NewJoinedNode(id uuid.UUID) *JoinedNode {
	return &JoinedNode{id: id}
}

func (j JoinedNode) GetID() uuid.UUID {
	return j.id
}

var ErrJoinedNodeNotFound = errors.New("joined node not found")
