package repositories

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

type JoinedNode struct {
	id uuid.UUID
}

func NewJoinedNode(id uuid.UUID) *JoinedNode {
	return &JoinedNode{id: id}
}

func (j JoinedNode) GetId() uuid.UUID {
	return j.id
}

var ErrJoinedNodeNotFound = errors.New("joined node not found")

type JoinedNodeRepository interface {
	Upsert(joinedNode *JoinedNode)
	Delete(joinedNode *JoinedNode)
	List(ctx context.Context) ([]*JoinedNode, error)
}
