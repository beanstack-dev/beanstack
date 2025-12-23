package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type Network struct {
	Base

	vni              int
	bridgeName       string
	vxlanAdapterName string
}

func NewNetwork(vni int, bridgeName string, vxlanAdapterName string) *Network {
	return &Network{
		Base:             NewBase(),
		vni:              vni,
		bridgeName:       bridgeName,
		vxlanAdapterName: vxlanAdapterName,
	}
}

func NewNetworkFromDB(vni int, bridgeName string, vxlanAdapterName string, base Base) *Network {
	return &Network{
		Base:             base,
		vni:              vni,
		bridgeName:       bridgeName,
		vxlanAdapterName: vxlanAdapterName,
	}
}

func (n *Network) GetVni() int {
	return n.vni
}

func (n *Network) GetBridgeName() string {
	return n.bridgeName
}

func (n *Network) GetVxlanAdapterName() string {
	return n.vxlanAdapterName
}

type NetworkFilter struct {
	id               *uuid.UUID
	vni              *int
	bridgeName       *string
	vxlanAdapterName *string
}

func NewNetworkFilter() *NetworkFilter {
	return &NetworkFilter{}
}

func (f *NetworkFilter) clone() *NetworkFilter {
	clone := *f
	return &clone
}

func (f *NetworkFilter) WithId(id uuid.UUID) *NetworkFilter {
	result := f.clone()
	result.id = &id
	return result
}

func (f *NetworkFilter) HasId() bool {
	return f.id != nil
}

func (f *NetworkFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *NetworkFilter) WithVni(vni int) *NetworkFilter {
	result := f.clone()
	result.vni = &vni
	return result
}

func (f *NetworkFilter) HasVni() bool {
	return f.vni != nil
}

func (f *NetworkFilter) GetVni() int {
	return pointer.DerefOrZero(f.vni)
}

func (f *NetworkFilter) WithBridgeName(bridgeName string) *NetworkFilter {
	result := f.clone()
	result.bridgeName = &bridgeName
	return result
}

func (f *NetworkFilter) HasBridgeName() bool {
	return f.bridgeName != nil
}

func (f *NetworkFilter) GetBridgeName() string {
	return pointer.DerefOrZero(f.bridgeName)
}

func (f *NetworkFilter) WithVxlanAdapterName(vxlanAdapterName string) *NetworkFilter {
	result := f.clone()
	result.vxlanAdapterName = &vxlanAdapterName
	return result
}

func (f *NetworkFilter) HasVxlanAdapterName() bool {
	return f.vxlanAdapterName != nil
}

func (f *NetworkFilter) GetVxlanAdapterName() string {
	return pointer.DerefOrZero(f.vxlanAdapterName)
}

var ErrNetworkNotFound = errors.New("network not found")

type NetworkRepository interface {
	Any(ctx context.Context, filter *NetworkFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkFilter) (*Network, error)
	First(ctx context.Context, filter *NetworkFilter) (*Network, error)
	Find(ctx context.Context, id uuid.UUID) (*Network, error)
	Insert(ctx context.Context, network *Network) error
}
