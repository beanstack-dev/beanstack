package manager

import (
	"time"

	"github.com/google/uuid"
)

type EventHandler interface {
	HandleEvent(ContainerEvent)
}

type ContainerEvent interface {
	__eventMarker()
}

type ContainerStartedEvent struct {
	InstanceId uuid.UUID
	Timestamp  time.Time
}

func (ContainerStartedEvent) __eventMarker() {}

type ContainerStoppedEvent struct {
	InstanceId uuid.UUID
	Timestamp  time.Time
}

func (ContainerStoppedEvent) __eventMarker() {}

type ContainerRestartedEvent struct {
	InstanceId uuid.UUID
	Timestamp  time.Time
}

func (ContainerRestartedEvent) __eventMarker() {}
