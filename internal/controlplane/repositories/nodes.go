package repositories

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type NodeFilter struct {
	id        *uuid.UUID
	machineID *string
	arch      *string
	nodePool  *string
}

func NewNodeFilter() *NodeFilter {
	return &NodeFilter{}
}

func (f *NodeFilter) clone() *NodeFilter {
	clone := *f
	return &clone
}

func (f *NodeFilter) WithID(id uuid.UUID) *NodeFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *NodeFilter) HasID() bool {
	return f.id != nil
}

func (f *NodeFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *NodeFilter) WithMachineID(machineID string) *NodeFilter {
	result := f.clone()
	result.machineID = &machineID

	return result
}

func (f *NodeFilter) HasMachineID() bool {
	return f.machineID != nil
}

func (f *NodeFilter) GetMachineID() string {
	return pointer.DerefOrZero(f.machineID)
}

func (f *NodeFilter) WithArch(arch string) *NodeFilter {
	result := f.clone()
	result.arch = &arch

	return result
}

func (f *NodeFilter) HasArch() bool {
	return f.arch != nil
}

func (f *NodeFilter) GetArch() string {
	return pointer.DerefOrZero(f.arch)
}

func (f *NodeFilter) WithNodePool(nodePool string) *NodeFilter {
	result := f.clone()
	result.nodePool = &nodePool

	return result
}

func (f *NodeFilter) HasNodePool() bool {
	return f.nodePool != nil
}

func (f *NodeFilter) GetNodePool() string {
	return pointer.DerefOrZero(f.nodePool)
}

type SchedulingFilter struct {
	NodePool        string
	SchedulingGroup string
	Arch            string
	CPUCount        uint32
	RAMBytes        uint64
	DiskBytes       uint64
	NodeID          *uuid.UUID
}

type NodeRepository interface {
	Any(ctx context.Context, filter *NodeFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NodeFilter) (*models.Node, error)
	First(ctx context.Context, filter *NodeFilter) (*models.Node, error)
	FindNodeForScheduling(ctx context.Context, filter SchedulingFilter) (*models.Node, error)
	List(ctx context.Context, filter *NodeFilter) ([]*models.Node, error)
	ListNodePools(ctx context.Context) ([]string, error)
	Insert(node *models.Node)
	Update(node *models.Node)
}
