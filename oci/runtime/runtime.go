package runtime

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"syscall"

	oci "github.com/opencontainers/runtime-spec/specs-go"
)

type Logger interface {
	Debugf(format string, args ...any)
}

type IoOption interface {
	getExtraArgs(containerId string, cmd *exec.Cmd) ([]string, error)
}

type pipeIoOption struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

func (p *pipeIoOption) getExtraArgs(containerId string, cmd *exec.Cmd) ([]string, error) {
	cmd.Stdin = p.Stdin
	cmd.Stdout = p.Stdout
	cmd.Stderr = p.Stderr

	return nil, nil
}

func PipeIo(stdin io.Reader, stdout io.Writer, stderr io.Writer) IoOption {
	return &pipeIoOption{
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
	}
}

type PtyReceiver chan *os.File

type ptyIoOption struct {
	logger       Logger
	ptyReceiver  PtyReceiver
	errorChannel chan error
}

func (p *ptyIoOption) getExtraArgs(containerId string, cmd *exec.Cmd) ([]string, error) {
	socketPath := "/tmp/container-pty-" + containerId + ".sock"
	_ = os.Remove(socketPath)

	cmd.Stdout = os.Stdout

	unixConn, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("failed to listen on socket: %w", err)
	}

	go func() {
		defer close(p.ptyReceiver)
		defer close(p.errorChannel)

		defer func() {
			err := unixConn.Close()
			if err != nil {
				p.logger.Debugf("closing pty socket listener %s: %s", socketPath, err)
			}
		}()

		conn, err := unixConn.AcceptUnix()
		if err != nil {
			p.errorChannel <- fmt.Errorf("failed accepting connection: %w", err)
			return
		}
		defer func() {
			err := conn.Close()
			if err != nil {
				p.logger.Debugf("closing pty socket connection %s: %s", socketPath, err)
			}
		}()

		buf := make([]byte, 1)
		oob := make([]byte, syscall.CmsgSpace(4))

		_, oobn, _, _, err := conn.ReadMsgUnix(buf, oob)
		if err != nil {
			p.errorChannel <- fmt.Errorf("failed reading from socket: %w", err)
			return
		}

		cms, err := syscall.ParseSocketControlMessage(oob[:oobn])
		if err != nil {
			p.errorChannel <- fmt.Errorf("failed parsing socket control message: %w", err)
			return
		}

		fds, err := syscall.ParseUnixRights(&cms[0])
		if err != nil {
			p.errorChannel <- fmt.Errorf("failed parsing unix rights: %w", err)
			return
		}

		ptyMaster := os.NewFile(uintptr(fds[0]), "pty-master")
		p.ptyReceiver <- ptyMaster
	}()

	return []string{"--console-socket", socketPath}, nil
}

func PtyIo(logger Logger) (IoOption, PtyReceiver, chan error) {
	ptyReceiver := make(chan *os.File, 1)
	errorChannel := make(chan error, 1)

	return &ptyIoOption{
		logger:       logger,
		ptyReceiver:  ptyReceiver,
		errorChannel: errorChannel,
	}, ptyReceiver, errorChannel
}

type CreateOpts struct {
	IoOptions IoOption
}

type Runtime interface {
	State(id string) (oci.State, error)
	Create(id string, bundlePath string, opts *CreateOpts) error
	Start(id string) error
	Kill(id string, signal syscall.Signal) error
	Delete(id string, force bool) error
}
