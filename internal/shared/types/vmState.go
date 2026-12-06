package types

type VMState string

const (
	VMStateRunning VMState = "running"
	VMStateStopped VMState = "stopped"
)
