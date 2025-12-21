package types

type InstanceState string

const (
	InstanceStateRunning  InstanceState = "running"
	InstanceStateStopped  InstanceState = "stopped"
	InstanceStateDeleted  InstanceState = "deleted"
	InstanceStateRebooted InstanceState = "rebooted"
)
