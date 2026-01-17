package types

type VmState string

const (
	VmStateRunning  VmState = "running"
	VmStateStopped  VmState = "stopped"
	VmStateDeleted  VmState = "deleted"
	VmStateRebooted VmState = "rebooted"
)
