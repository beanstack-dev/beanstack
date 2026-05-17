package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type Network struct {
	Base
	name string
	vni  uint32
}

func NewNetwork(id uuid.UUID, name string, vni uint32) *Network {
	return &Network{
		Base: NewBaseWithId(id),
		name: name,
		vni:  vni,
	}
}

func NewNetworkFromDB(name string, vni uint32, base Base) *Network {
	return &Network{
		Base: base,
		name: name,
		vni:  vni,
	}
}

func (n *Network) GetName() string {
	return n.name
}

func (n *Network) GetVni() uint32 {
	return n.vni
}

type NetworkFilter struct {
	ids  *[]uuid.UUID
	vni  *uint32
	name *string
}

func NewNetworkFilter() *NetworkFilter {
	return &NetworkFilter{}
}

func (f *NetworkFilter) Clone() *NetworkFilter {
	clone := *f
	return &clone
}

func (f *NetworkFilter) WithId(id uuid.UUID) *NetworkFilter {
	result := f.Clone()
	result.ids = &[]uuid.UUID{id}
	return result
}

func (f *NetworkFilter) WithIds(ids []uuid.UUID) *NetworkFilter {
	result := f.Clone()
	result.ids = &ids
	return result
}

func (f *NetworkFilter) HasIds() bool {
	return f.ids != nil
}

func (f *NetworkFilter) GetIds() []uuid.UUID {
	return pointer.DerefOrZero(f.ids)
}

func (f *NetworkFilter) WithVni(vni uint32) *NetworkFilter {
	result := f.Clone()
	result.vni = &vni
	return result
}

func (f *NetworkFilter) HasVni() bool {
	return f.vni != nil
}

func (f *NetworkFilter) GetVni() uint32 {
	return pointer.DerefOrZero(f.vni)
}

func (f *NetworkFilter) WithName(name string) *NetworkFilter {
	result := f.Clone()
	result.name = &name
	return result
}

func (f *NetworkFilter) HasName() bool {
	return f.name != nil
}

func (f *NetworkFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

var ErrNetworkNotFound = errors.New("network not found")

type NetworkRepository interface {
	Any(ctx context.Context, filter *NetworkFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkFilter) (*Network, error)
	First(ctx context.Context, filter *NetworkFilter) (*Network, error)
	Find(ctx context.Context, id uuid.UUID) (*Network, error)
	List(ctx context.Context, filter *NetworkFilter) ([]*Network, error)
	Insert(network *Network)
	Delete(network *Network)
}
