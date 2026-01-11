package types

type ContainerState string

const (
	ContainerStateRunning  ContainerState = "running"
	ContainerStateStopped  ContainerState = "stopped"
	ContainerStateDeleted  ContainerState = "deleted"
	ContainerStateRebooted ContainerState = "rebooted"
)
