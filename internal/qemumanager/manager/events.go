package manager

import (
	"time"

	"github.com/google/uuid"
)

type EventHandler interface {
	HandleEvent(VMEvent)
}

type VMEvent interface {
	eventMarker()
}

type VMStartedEvent struct {
	InstanceID uuid.UUID
	Timestamp  time.Time
}

func (VMStartedEvent) eventMarker() {}

type VMStoppedEvent struct {
	InstanceID     uuid.UUID
	Timestamp      time.Time
	GuestInitiated bool
}

func (VMStoppedEvent) eventMarker() {}

type VMRestartedEvent struct {
	InstanceID     uuid.UUID
	Timestamp      time.Time
	GuestInitiated bool
}

func (VMRestartedEvent) eventMarker() {}
