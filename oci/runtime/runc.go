package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"syscall"

	oci "github.com/opencontainers/runtime-spec/specs-go"
)

type RuncRuntime struct {
	executablePath string
}

func NewRuncRuntime(executablePath string) Runtime {
	return &RuncRuntime{
		executablePath: executablePath,
	}
}

func (c *RuncRuntime) State(id string) (oci.State, error) {
	var result oci.State

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cmd := exec.Command(c.executablePath, "state", id)

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return result, fmt.Errorf("getting container %s state: %s: %w", id, stderr.String(), err)
	}

	if cmd.Err != nil {
		return result, fmt.Errorf("getting container %s state: %s: %s", id, stderr.String(), cmd.Err.Error())
	}

	err = json.Unmarshal(stdout.Bytes(), &result)
	if err != nil {
		return result, fmt.Errorf("deserializing container %s state: %w", id, err)
	}

	return result, nil
}

func (c *RuncRuntime) Create(id string, bundlePath string, opts *CreateOpts) error {
	args := []string{"create"}

	if opts != nil && opts.ConsoleSocket != "" {
		args = append(args, fmt.Sprintf("--console-socket=%s", opts.ConsoleSocket))
	}

	args = append(args, fmt.Sprintf("--bundle=%s", bundlePath))
	args = append(args, id)
	cmd := exec.Command(c.executablePath, args...)

	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil

	err := cmd.Run()

	if err != nil {
		return fmt.Errorf("creating container %s: %w", id, err)
	}

	if cmd.Err != nil {
		return fmt.Errorf("creating container %s: %s", id, cmd.Err.Error())
	}

	return nil
}

func (c *RuncRuntime) Start(id string, detached bool) error {
	cmd := exec.Command(c.executablePath, "start", id)

	if detached {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}

	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil

	err := cmd.Run()

	if err != nil {
		return fmt.Errorf("starting container %s: %w", id, err)
	}

	if cmd.Err != nil {
		return fmt.Errorf("starting container %s: %s", id, cmd.Err.Error())
	}

	return nil
}

func (c *RuncRuntime) Kill(id string, signal syscall.Signal) error {
	cmd := exec.Command(c.executablePath, "kill", id, fmt.Sprintf("%d", signal))
	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("killing container %s, %w", id, err)
	}

	if cmd.Err != nil {
		return fmt.Errorf("killing container %s: %s", id, cmd.Err.Error())
	}

	return nil
}

func (c *RuncRuntime) Delete(id string) error {
	cmd := exec.Command(c.executablePath, "delete", id)
	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("deleting container %s: %w", id, err)
	}

	if cmd.Err != nil {
		return fmt.Errorf("deleting container %s: %s", id, cmd.Err.Error())
	}

	return nil
}
