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
	VniNetworkIdChange VniChange = iota
	VniConfirmedChange
)

type Vni struct {
	Base
	change.List[VniChange]

	vni uint32

	networkId *string
	confirmed bool
}

func NewVni(vni uint32) *Vni {
	return &Vni{
		Base: NewBase(),
		List: change.NewChanges[VniChange](),
		vni:  vni,
	}
}

func NewVniFromDB(vni uint32, networkId *string, confirmed bool, base Base) *Vni {
	return &Vni{
		Base:      base,
		List:      change.NewChanges[VniChange](),
		vni:       vni,
		networkId: networkId,
		confirmed: confirmed,
	}
}

func (v *Vni) GetVni() uint32 {
	return v.vni
}

func (v *Vni) GetNetworkId() *string {
	return v.networkId
}

func (v *Vni) SetNetworkId(networkId *string) {
	if v.networkId == networkId {
		return
	}

	v.networkId = networkId
	v.TrackChange(VniNetworkIdChange)
}

func (v *Vni) IsConfirmed() bool {
	return v.confirmed
}

func (v *Vni) SetConfirmed(confirmed bool) {
	if v.confirmed == confirmed {
		return
	}

	v.confirmed = confirmed
	v.TrackChange(VniConfirmedChange)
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

func (f *VniFilter) WithId(id uuid.UUID) *VniFilter {
	result := f.clone()
	result.id = &id
	return result
}

func (f *VniFilter) HasId() bool {
	return f.id != nil
}

func (f *VniFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

var ErrVniNotFound = errors.New("VNI not found")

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
