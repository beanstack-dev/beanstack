package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type VniChange int

const (
	VniNetworkIDChange VniChange = iota
)

type Vni struct {
	Base
	change.List[VniChange]

	vni uint32

	networkID *uuid.UUID
}

func NewVni(vni uint32) *Vni {
	return &Vni{
		Base: NewBase(),
		List: change.NewChanges[VniChange](),
		vni:  vni,
	}
}

func NewVniFromDB(vni uint32, networkID *uuid.UUID, base Base) *Vni {
	return &Vni{
		Base:      base,
		List:      change.NewChanges[VniChange](),
		vni:       vni,
		networkID: networkID,
	}
}

func (v *Vni) GetVni() uint32 {
	return v.vni
}

func (v *Vni) GetNetworkID() *uuid.UUID {
	return v.networkID
}

func (v *Vni) SetNetworkID(networkID *uuid.UUID) {
	if v.networkID == networkID {
		return
	}

	v.networkID = networkID
	v.TrackChange(VniNetworkIDChange)
}

type VniFilter struct {
	id *uuid.UUID
}

func NewVniFilter() *VniFilter {
	return &VniFilter{}
}

func (f *VniFilter) clone() *VniFilter {
	clone := *f
	return &clone
}

func (f *VniFilter) WithID(id uuid.UUID) *VniFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *VniFilter) HasID() bool {
	return f.id != nil
}

func (f *VniFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

var ErrVniNotFound = errors.New("VNI not found")

var ErrVniContended = errors.New("vni contended")

type VniRepository interface {
	Any(ctx context.Context, filter *VniFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VniFilter) (*Vni, error)
	First(ctx context.Context, filter *VniFilter) (*Vni, error)
	Find(ctx context.Context, id uuid.UUID) (*Vni, error)
	FindFree(ctx context.Context) (*Vni, error)
	GetNextVni(ctx context.Context) (uint32, error)
	Insert(vni *Vni)
	Update(vni *Vni)
}
