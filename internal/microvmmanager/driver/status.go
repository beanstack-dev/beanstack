package driver

type Status string

const (
	Uninitialized Status = "uninitialized"
	Stopped       Status = "stopped"
	Running       Status = "running"
	Paused        Status = "paused"
	Unknown       Status = "unknown"
)

func mapVmState(state string) Status {
	switch state {
	case "Created", "Shutdown":
		return Stopped
	case "Running":
		return Running
	case "Paused":
		return Paused
	default:
		return Unknown
	}
}
