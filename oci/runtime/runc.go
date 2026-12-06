package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"
	"syscall"

	oci "github.com/opencontainers/runtime-spec/specs-go"
)

func environWithoutNotifySocket() []string {
	env := os.Environ()

	filtered := env[:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, "NOTIFY_SOCKET=") {
			filtered = append(filtered, kv)
		}
	}

	return filtered
}

type RuncRuntime struct {
	executablePath string
	logger         Logger
}

func NewRuncRuntime(executablePath string, logger Logger) Runtime {
	return &RuncRuntime{
		executablePath: executablePath,
		logger:         logger,
	}
}

func (c *RuncRuntime) State(id string) (oci.State, error) {
	var result oci.State

	var (
		stdout bytes.Buffer
		stderr bytes.Buffer
	)

	cmd := exec.Command(c.executablePath, "state", id) //nolint:gosec // The runtime binary is configured, and exec runs no shell.
	cmd.Env = environWithoutNotifySocket()

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return result, fmt.Errorf("getting container %s state: %s: %w", id, stderr.String(), err)
	}

	err = json.Unmarshal(stdout.Bytes(), &result)
	if err != nil {
		return result, fmt.Errorf("deserializing container %s state: %w", id, err)
	}

	return result, nil
}

func (c *RuncRuntime) Create(id string, bundlePath string, opts *CreateOpts) error {
	cmd := exec.Command(c.executablePath) //nolint:gosec // The runtime binary is configured, and exec runs no shell.
	cmd.Env = environWithoutNotifySocket()
	args := []string{c.executablePath, "create"}

	if opts != nil && opts.IoOptions != nil {
		extraArgs, err := opts.IoOptions.getExtraArgs(id, cmd)
		if err != nil {
			return fmt.Errorf("getting io args for container %s: %w", id, err)
		}

		args = append(args, extraArgs...)
	}

	args = append(args, fmt.Sprintf("--bundle=%s", bundlePath))
	args = append(args, id)

	cmd.Args = args

	stderrPath := ""
	if f, ok := cmd.Stderr.(*os.File); ok {
		stderrPath = f.Name()
	} else {
		stderrPath = path.Join(bundlePath, "create-stderr.log")

		stderrFile, err := os.Create(stderrPath) //nolint:gosec // The path is inside the container's bundle.
		if err != nil {
			return fmt.Errorf("creating stderr capture file for container %s: %w", id, err)
		}

		defer func() {
			err := stderrFile.Close()
			if err != nil {
				c.logger.Debugf("closing %s: %s", stderrPath, err)
			}
		}()

		cmd.Stderr = stderrFile
	}

	err := cmd.Run()
	if err != nil {
		stderrBytes, _ := os.ReadFile(stderrPath) //nolint:gosec // The path is inside the container's bundle.
		return fmt.Errorf("creating container %s: %s: %w", id, stderrBytes, err)
	}

	return nil
}

func (c *RuncRuntime) Start(id string) error {
	cmd := exec.Command(c.executablePath, "start", id) //nolint:gosec // The runtime binary is configured, and exec runs no shell.
	cmd.Env = environWithoutNotifySocket()

	cmd.Stdin = nil
	cmd.Stdout = nil

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("starting container %s: %s: %w", id, stderr.String(), err)
	}

	return nil
}

func (c *RuncRuntime) Kill(id string, signal syscall.Signal) error {
	cmd := exec.Command(c.executablePath, "kill", id, fmt.Sprintf("%d", signal)) //nolint:gosec // The runtime binary is configured, and exec runs no shell.
	cmd.Env = environWithoutNotifySocket()

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("killing container %s: %s: %w", id, stderr.String(), err)
	}

	return nil
}

func (c *RuncRuntime) Delete(id string, force bool) error {
	args := []string{"delete"}
	if force {
		args = append(args, "--force")
	}

	args = append(args, id)

	cmd := exec.Command(c.executablePath, args...) //nolint:gosec // The runtime binary is configured, and exec runs no shell.
	cmd.Env = environWithoutNotifySocket()

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("deleting container %s: %s: %w", id, stderr.String(), err)
	}

	return nil
}
