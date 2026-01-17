package types

type VmState string

const (
	InstanceStateRunning  VmState = "running"
	InstanceStateStopped  VmState = "stopped"
	InstanceStateDeleted  VmState = "deleted"
	InstanceStateRebooted VmState = "rebooted"
)
