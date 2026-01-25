package runtime

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"syscall"

	oci "github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"
)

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
	ptyReceiver  PtyReceiver
	errorChannel chan error
}

func (p *ptyIoOption) getExtraArgs(containerId string, _ *exec.Cmd) ([]string, error) {
	socketPath := "/tmp/container-pty-" + containerId + ".sock"
	unixConn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: socketPath, Net: "unixgram"})
	if err != nil {
		return nil, fmt.Errorf("failed to listen on socket: %w", err)
	}

	go func() {
		defer close(p.ptyReceiver)
		defer close(p.errorChannel)

		defer unixConn.Close()

		buf := make([]byte, 1)                 // normal data
		oob := make([]byte, unix.CmsgSpace(4)) // space for 1 FD

		n, oobn, _, _, err := unixConn.ReadMsgUnix(buf, oob)
		if err != nil {
			p.errorChannel <- fmt.Errorf("reading from socket: %w", err)
			return
		}
		if n == 0 || oobn == 0 {
			p.errorChannel <- fmt.Errorf("no data received")
			return
		}

		cms, err := unix.ParseSocketControlMessage(oob[:oobn])
		if err != nil {
			p.errorChannel <- fmt.Errorf("parsing socket control message: %w", err)
			return
		}

		if len(cms) == 0 {
			p.errorChannel <- fmt.Errorf("no socket control message received")
			return
		}

		if len(cms) > 1 {
			p.errorChannel <- fmt.Errorf("multiple socket control messages received")
			return
		}

		cm := cms[0]
		fds, err := unix.ParseUnixRights(&cm)
		if err != nil {
			p.errorChannel <- fmt.Errorf("parsing unix rights: %w", err)
			return
		}

		if len(fds) == 0 {
			p.errorChannel <- fmt.Errorf("no file descriptors received")
		}

		if len(fds) > 0 {
			p.errorChannel <- fmt.Errorf("multiple file descriptors received")
			return
		}

		ptyMaster := os.NewFile(uintptr(fds[0]), "pty-master")
		p.ptyReceiver <- ptyMaster
	}()

	return []string{"--console-socket", socketPath}, nil
}

func PtyIo() (IoOption, PtyReceiver, chan error) {
	ptyReceiver := make(chan *os.File, 1)
	errorChannel := make(chan error, 1)

	return &ptyIoOption{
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
