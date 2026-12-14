package models

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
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

var ErrVolumeNotFound = errors.New("volume not found")

var ErrVolumeNameTaken = errors.New("a volume with this name already exists")

var (
	ErrVolumeAttached                   = errors.New("volume is attached, detach it first")
	ErrVolumeAlreadyAttached            = errors.New("volume is already attached")
	ErrVolumeNotReady                   = errors.New("volume is not ready")
	ErrVolumeAttachNeedsStoppedInstance = errors.New("volumes can only be attached while the instance's desired state is stopped")
	ErrVolumeDetachNeedsStoppedInstance = errors.New("volumes can only be detached while the instance's desired state is stopped")
	ErrVolumeNodeOnlyForNodeLocalPools  = errors.New("a node is only valid for volumes in node-local pools")
	ErrNoNodeForNodeLocalVolume         = errors.New("the cluster has no node to place a node-local volume on")
	ErrNodeLocalVolumeNeedsNode         = errors.New("the cluster has more than one node, a volume in a node-local pool needs a node")
	ErrBlockVolumeOnContainer           = errors.New("a block volume cannot be attached to a container, use a filesystem volume")
	ErrFilesystemVolumeOnVM             = errors.New("a filesystem volume can only be attached to a container, use a block volume")
	ErrVolumeDestinationNotAllowed      = errors.New("a destination is only valid for filesystem volumes attached to containers")
	ErrVolumeDestinationRequired        = errors.New("a destination is required when attaching a filesystem volume to a container")
	ErrVolumeOnDifferentNode            = errors.New("volume lives on a different node than the instance")
)
