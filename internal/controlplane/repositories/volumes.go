package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type VolumeContent string

const (
	VolumeContentBlock      VolumeContent = "block"
	VolumeContentFilesystem VolumeContent = "filesystem"
)

type VolumeStatus string

const (
	VolumeStatusPending  VolumeStatus = "pending"
	VolumeStatusReady    VolumeStatus = "ready"
	VolumeStatusDeleting VolumeStatus = "deleting"
)

type VolumeChange int

const (
	VolumeStatusChange VolumeChange = iota
	VolumeStatusErrorChange
	VolumeAttachedInstanceIDChange
	VolumeDestinationChange
)

type Volume struct {
	Base
	change.List[VolumeChange]

	name   string
	serial string

	poolID uuid.UUID
	nodeID *uuid.UUID

	sizeBytes uint64
	content   VolumeContent

	status      VolumeStatus
	statusError *string

	attachedInstanceID *uuid.UUID
	destination        *string
}

func NewVolume(
	id uuid.UUID,
	name string,
	serial string,
	poolID uuid.UUID,
	nodeID *uuid.UUID,
	sizeBytes uint64,
	content VolumeContent,
) *Volume {
	return &Volume{
		Base:      NewBaseWithID(id),
		List:      change.NewChanges[VolumeChange](),
		name:      name,
		serial:    serial,
		poolID:    poolID,
		nodeID:    nodeID,
		sizeBytes: sizeBytes,
		content:   content,
		status:    VolumeStatusPending,
	}
}

func NewVolumeFromDB(
	name string,
	serial string,
	poolID uuid.UUID,
	nodeID *uuid.UUID,
	sizeBytes uint64,
	content VolumeContent,
	status VolumeStatus,
	statusError *string,
	attachedInstanceID *uuid.UUID,
	destination *string,
	base Base,
) *Volume {
	return &Volume{
		Base:               base,
		List:               change.NewChanges[VolumeChange](),
		name:               name,
		serial:             serial,
		poolID:             poolID,
		nodeID:             nodeID,
		sizeBytes:          sizeBytes,
		content:            content,
		status:             status,
		statusError:        statusError,
		attachedInstanceID: attachedInstanceID,
		destination:        destination,
	}
}

func (v *Volume) GetName() string {
	return v.name
}

func (v *Volume) GetSerial() string {
	return v.serial
}

func (v *Volume) GetPoolID() uuid.UUID {
	return v.poolID
}

func (v *Volume) GetNodeID() *uuid.UUID {
	return v.nodeID
}

func (v *Volume) GetSizeBytes() uint64 {
	return v.sizeBytes
}

func (v *Volume) GetContent() VolumeContent {
	return v.content
}

func (v *Volume) GetStatus() VolumeStatus {
	return v.status
}

func (v *Volume) SetStatus(status VolumeStatus) {
	if v.status == status {
		return
	}

	v.status = status
	v.TrackChange(VolumeStatusChange)
}

func (v *Volume) GetStatusError() *string {
	return v.statusError
}

func (v *Volume) GetAttachedInstanceID() *uuid.UUID {
	return v.attachedInstanceID
}

func (v *Volume) SetAttachedInstanceID(attachedInstanceID *uuid.UUID) {
	if v.attachedInstanceID == attachedInstanceID {
		return
	}

	v.attachedInstanceID = attachedInstanceID
	v.TrackChange(VolumeAttachedInstanceIDChange)
}

func (v *Volume) GetDestination() *string {
	return v.destination
}

func (v *Volume) SetDestination(destination *string) {
	if pointer.DerefOrZero(v.destination) == pointer.DerefOrZero(destination) {
		return
	}

	v.destination = destination
	v.TrackChange(VolumeDestinationChange)
}

func (v *Volume) SetStatusError(statusError *string) {
	if pointer.DerefOrZero(v.statusError) == pointer.DerefOrZero(statusError) {
		return
	}

	v.statusError = statusError
	v.TrackChange(VolumeStatusErrorChange)
}

type VolumeFilter struct {
	ids                *[]uuid.UUID
	name               *string
	poolID             *uuid.UUID
	statuses           *[]VolumeStatus
	attachedInstanceID *uuid.UUID
}

func NewVolumeFilter() *VolumeFilter {
	return &VolumeFilter{}
}

func (f *VolumeFilter) Clone() *VolumeFilter {
	clone := *f
	return &clone
}

func (f *VolumeFilter) WithID(id uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.ids = &[]uuid.UUID{id}

	return result
}

func (f *VolumeFilter) WithIDs(ids []uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.ids = &ids

	return result
}

func (f *VolumeFilter) HasIDs() bool {
	return f.ids != nil
}

func (f *VolumeFilter) GetIDs() []uuid.UUID {
	return pointer.DerefOrZero(f.ids)
}

func (f *VolumeFilter) WithName(name string) *VolumeFilter {
	result := f.Clone()
	result.name = &name

	return result
}

func (f *VolumeFilter) HasName() bool {
	return f.name != nil
}

func (f *VolumeFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

func (f *VolumeFilter) WithPoolID(poolID uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.poolID = &poolID

	return result
}

func (f *VolumeFilter) HasPoolID() bool {
	return f.poolID != nil
}

func (f *VolumeFilter) GetPoolID() uuid.UUID {
	return pointer.DerefOrZero(f.poolID)
}

func (f *VolumeFilter) WithAttachedInstanceID(attachedInstanceID uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.attachedInstanceID = &attachedInstanceID

	return result
}

func (f *VolumeFilter) HasAttachedInstanceID() bool {
	return f.attachedInstanceID != nil
}

func (f *VolumeFilter) GetAttachedInstanceID() uuid.UUID {
	return pointer.DerefOrZero(f.attachedInstanceID)
}

func (f *VolumeFilter) WithStatuses(statuses []VolumeStatus) *VolumeFilter {
	result := f.Clone()
	result.statuses = &statuses

	return result
}

func (f *VolumeFilter) HasStatuses() bool {
	return f.statuses != nil
}

func (f *VolumeFilter) GetStatuses() []VolumeStatus {
	return pointer.DerefOrZero(f.statuses)
}

var ErrVolumeNotFound = errors.New("volume not found")

var ErrVolumeNameTaken = errors.New("a volume with this name already exists")

type VolumeRepository interface {
	Any(ctx context.Context, filter *VolumeFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VolumeFilter) (*Volume, error)
	First(ctx context.Context, filter *VolumeFilter) (*Volume, error)
	Find(ctx context.Context, id uuid.UUID) (*Volume, error)
	List(ctx context.Context, filter *VolumeFilter) ([]*Volume, error)
	Insert(volume *Volume)
	Update(volume *Volume)
	Delete(volume *Volume)
}
