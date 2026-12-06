package manager

import (
	"time"

	"github.com/google/uuid"
)

type EventHandler interface {
	HandleEvent(ContainerEvent)
}

type ContainerEvent interface {
	eventMarker()
}

type ContainerStartedEvent struct {
	InstanceID uuid.UUID
	Timestamp  time.Time
}

func (ContainerStartedEvent) eventMarker() {}

type ContainerStoppedEvent struct {
	InstanceID uuid.UUID
	Timestamp  time.Time
}

func (ContainerStoppedEvent) eventMarker() {}

type ContainerRestartedEvent struct {
	InstanceID uuid.UUID
	Timestamp  time.Time
}

func (ContainerRestartedEvent) eventMarker() {}
