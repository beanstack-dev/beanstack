package repositories

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type InstanceFilter struct {
	id                *uuid.UUID
	name              *string
	nodeID            *uuid.UUID
	reservationStatus *models.ReservationStatus
}

func NewInstanceFilter() *InstanceFilter {
	return &InstanceFilter{}
}

func (f *InstanceFilter) Clone() *InstanceFilter {
	clone := *f
	return &clone
}

func (f *InstanceFilter) WithID(id uuid.UUID) *InstanceFilter {
	result := f.Clone()
	result.id = &id

	return result
}

func (f *InstanceFilter) HasID() bool {
	return f.id != nil
}

func (f *InstanceFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *InstanceFilter) WithName(name string) *InstanceFilter {
	result := f.Clone()
	result.name = &name

	return result
}

func (f *InstanceFilter) HasName() bool {
	return f.name != nil
}

func (f *InstanceFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

func (f *InstanceFilter) WithNodeID(nodeID uuid.UUID) *InstanceFilter {
	result := f.Clone()
	result.nodeID = &nodeID

	return result
}

func (f *InstanceFilter) HasNodeID() bool {
	return f.nodeID != nil
}

func (f *InstanceFilter) GetNodeID() uuid.UUID {
	return pointer.DerefOrZero(f.nodeID)
}

func (f *InstanceFilter) WithReservationStatus(reservationStatus models.ReservationStatus) *InstanceFilter {
	result := f.Clone()
	result.reservationStatus = &reservationStatus

	return result
}

func (f *InstanceFilter) HasReservationStatus() bool {
	return f.reservationStatus != nil
}

func (f *InstanceFilter) GetReservationStatus() models.ReservationStatus {
	return pointer.DerefOrZero(f.reservationStatus)
}

type InstanceRepository interface {
	Any(ctx context.Context, filter *InstanceFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *InstanceFilter) (*models.Instance, error)
	First(ctx context.Context, filter *InstanceFilter) (*models.Instance, error)
	List(ctx context.Context, filter *InstanceFilter) ([]*models.Instance, error)
	Insert(instance *models.Instance)
	Update(instance *models.Instance)
	Delete(instance *models.Instance)
}
