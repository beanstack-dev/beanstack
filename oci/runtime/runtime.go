package runtime

import (
	"syscall"

	oci "github.com/opencontainers/runtime-spec/specs-go"
)

type CreateOpts struct {
	ConsoleSocket string
}

type Runtime interface {
	State(id string) (oci.State, error)
	Create(id string, bundlePath string, opts *CreateOpts) error
	Start(id string, detached bool) error
	Kill(id string, signal syscall.Signal) error
	Delete(id string) error
}
