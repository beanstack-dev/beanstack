package models

import (
	"beanstack/internal/utils/change"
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

var ErrVniNotFound = errors.New("VNI not found")

var ErrVniContended = errors.New("vni contended")
