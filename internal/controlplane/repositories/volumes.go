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
)

type Volume struct {
	Base
	change.List[VolumeChange]

	name   string
	serial string

	poolId uuid.UUID
	nodeId *uuid.UUID

	sizeBytes uint64
	content   VolumeContent

	status      VolumeStatus
	statusError *string
}

func NewVolume(
	id uuid.UUID,
	name string,
	serial string,
	poolId uuid.UUID,
	nodeId *uuid.UUID,
	sizeBytes uint64,
	content VolumeContent,
) *Volume {
	return &Volume{
		Base:      NewBaseWithId(id),
		List:      change.NewChanges[VolumeChange](),
		name:      name,
		serial:    serial,
		poolId:    poolId,
		nodeId:    nodeId,
		sizeBytes: sizeBytes,
		content:   content,
		status:    VolumeStatusPending,
	}
}

func NewVolumeFromDB(
	name string,
	serial string,
	poolId uuid.UUID,
	nodeId *uuid.UUID,
	sizeBytes uint64,
	content VolumeContent,
	status VolumeStatus,
	statusError *string,
	base Base,
) *Volume {
	return &Volume{
		Base:        base,
		List:        change.NewChanges[VolumeChange](),
		name:        name,
		serial:      serial,
		poolId:      poolId,
		nodeId:      nodeId,
		sizeBytes:   sizeBytes,
		content:     content,
		status:      status,
		statusError: statusError,
	}
}

func (v *Volume) GetName() string {
	return v.name
}

func (v *Volume) GetSerial() string {
	return v.serial
}

func (v *Volume) GetPoolId() uuid.UUID {
	return v.poolId
}

func (v *Volume) GetNodeId() *uuid.UUID {
	return v.nodeId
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

func (v *Volume) SetStatusError(statusError *string) {
	if pointer.DerefOrZero(v.statusError) == pointer.DerefOrZero(statusError) {
		return
	}

	v.statusError = statusError
	v.TrackChange(VolumeStatusErrorChange)
}

type VolumeFilter struct {
	ids      *[]uuid.UUID
	name     *string
	poolId   *uuid.UUID
	statuses *[]VolumeStatus
}

func NewVolumeFilter() *VolumeFilter {
	return &VolumeFilter{}
}

func (f *VolumeFilter) Clone() *VolumeFilter {
	clone := *f
	return &clone
}

func (f *VolumeFilter) WithId(id uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.ids = &[]uuid.UUID{id}
	return result
}

func (f *VolumeFilter) WithIds(ids []uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.ids = &ids
	return result
}

func (f *VolumeFilter) HasIds() bool {
	return f.ids != nil
}

func (f *VolumeFilter) GetIds() []uuid.UUID {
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

func (f *VolumeFilter) WithPoolId(poolId uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.poolId = &poolId
	return result
}

func (f *VolumeFilter) HasPoolId() bool {
	return f.poolId != nil
}

func (f *VolumeFilter) GetPoolId() uuid.UUID {
	return pointer.DerefOrZero(f.poolId)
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
