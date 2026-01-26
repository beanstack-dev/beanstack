package types

type MicroVmState string

const (
	MicroVmStateRunning  MicroVmState = "running"
	MicroVmStateStopped  MicroVmState = "stopped"
	MicroVmStateDeleted  MicroVmState = "deleted"
	MicroVmStateRebooted MicroVmState = "rebooted"
)
