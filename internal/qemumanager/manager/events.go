package manager

import (
	"time"

	"github.com/google/uuid"
)

type EventHandler interface {
	HandleEvent(VmEvent)
}

type VmEvent interface {
	__eventMarker()
}

type VmStartedEvent struct {
	InstanceId uuid.UUID
	Timestamp  time.Time
}

func (VmStartedEvent) __eventMarker() {}

type VmStoppedEvent struct {
	InstanceId     uuid.UUID
	Timestamp      time.Time
	GuestInitiated bool
}

func (VmStoppedEvent) __eventMarker() {}

type VmRestartedEvent struct {
	InstanceId     uuid.UUID
	Timestamp      time.Time
	GuestInitiated bool
}

func (VmRestartedEvent) __eventMarker() {}
