package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type Node struct {
	Base
}

func NewNode() *Node {
	return &Node{
		Base: NewBase(),
	}
}

func NewNodeFromDb(base Base) *Node {
	return &Node{
		Base: base,
	}
}

type NodeFilter struct {
	id *uuid.UUID
}

func NewNodeFilter() *NodeFilter {
	return &NodeFilter{}
}

func (f *NodeFilter) clone() *NodeFilter {
	clone := *f
	return &clone
}

func (f *NodeFilter) WithId(id uuid.UUID) *NodeFilter {
	result := f.clone()
	result.id = &id
	return result
}

func (f *NodeFilter) HasId() bool {
	return f.id == nil
}

func (f *NodeFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

var ErrNodeNotFound = errors.New("node not found")

type NodeRepository interface {
	First(ctx context.Context, filter *NodeFilter) (*Node, error)
	Insert(ctx context.Context, node *Node) error
}
