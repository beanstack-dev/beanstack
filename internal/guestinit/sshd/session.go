package sshd

import (
	"beanstack/internal/guestinit/accounts"
	"beanstack/internal/guestinit/logging"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"
)

const defaultTerm = "xterm"

type session struct {
	log     *logging.Logger
	user    string
	channel ssh.Channel

	ptmx  *os.File
	slave *os.File
	term  string

	started bool
}

func (s *session) serve(requests <-chan *ssh.Request) {
	defer s.log.CloseAndLog(s.channel, "ssh channel")
	defer s.closePty()

	for request := range requests {
		switch request.Type {
		case "pty-req":
			s.reply(request, s.attachPty(request.Payload))

		case "window-change":
			s.resize(request.Payload)
			s.reply(request, true)

		case "shell":
			s.handleStart(request, nil)

		case "exec":
			arguments, ok := execArguments(request.Payload)
			if !ok {
				s.log.Warnf("exec request with a malformed payload from %s", s.user)
				s.reply(request, false)

				continue
			}

			s.handleStart(request, arguments)

		default:
			s.reply(request, false)
		}
	}
}

func (s *session) attachPty(payload []byte) bool {
	if s.ptmx != nil || s.started {
		s.log.Warnf("pty-req on an already set up session from %s", s.user)
		return false
	}

	ptmx, slave, err := newPty()
	if err != nil {
		s.log.Errorf("%v", err)
		return false
	}

	s.ptmx = ptmx
	s.slave = slave
	s.term = ptyTerm(payload)

	setWindowSize(s.log, s.ptmx, payload)

	return true
}

func (s *session) resize(payload []byte) {
	if s.ptmx == nil {
		return
	}

	resizeWindow(s.log, s.ptmx, payload)
}

func (s *session) closePty() {
	if s.ptmx != nil {
		s.log.CloseAndLog(s.ptmx, "pty master")
	}

	if s.slave != nil {
		s.log.CloseAndLog(s.slave, "pty slave")
	}
}

func (s *session) handleStart(request *ssh.Request, arguments []string) {
	if s.started {
		s.reply(request, false)
		return
	}

	s.started = true

	s.reply(request, true)

	go func() {
		s.run(arguments)
		s.log.CloseAndLog(s.channel, "ssh channel")
	}()
}

func (s *session) run(arguments []string) {
	account, err := accounts.Lookup(s.user)
	if err != nil {
		s.log.Errorf("resolving %s: %v", s.user, err)
		return
	}

	if account == nil {
		s.log.Errorf("unknown user %q", s.user)
		return
	}

	shell := account.LoginShell()

	term := s.term
	if term == "" {
		term = defaultTerm
	}

	command := exec.Command(shell, arguments...) //nolint:gosec // The shell is the authenticated user's login shell.
	command.Dir = account.Home
	command.Env = []string{
		"HOME=" + account.Home,
		"USER=" + s.user,
		"SHELL=" + shell,
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"TERM=" + term,
	}
	command.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: account.UID, Gid: account.Gid},
	}

	var (
		status int
		runErr error
	)

	if s.slave != nil {
		status, runErr = s.runOnPty(command)
	} else {
		status, runErr = s.runOnPipes(command)
	}

	if runErr != nil {
		s.log.Errorf("running %s for %s: %v", shell, s.user, runErr)
	}

	_, err = s.channel.SendRequest("exit-status", false, exitStatusPayload(status))
	if err != nil {
		s.log.Debugf("sending exit status to %s: %s", s.user, err)
	}
}

func (s *session) runOnPty(command *exec.Cmd) (int, error) {
	command.Stdin = s.slave
	command.Stdout = s.slave
	command.Stderr = s.slave
	command.SysProcAttr.Setsid = true
	command.SysProcAttr.Setctty = true
	command.SysProcAttr.Ctty = 0

	err := command.Start()
	if err != nil {
		return 0, fmt.Errorf("starting: %w", err)
	}

	s.log.CloseAndLog(s.slave, "pty slave")

	go s.copy(s.ptmx, s.channel, "pty input")

	s.copy(s.channel, s.ptmx, "pty output")

	err = command.Wait()

	return exitStatusOf(err), nil
}

func (s *session) runOnPipes(command *exec.Cmd) (int, error) {
	stdin, err := command.StdinPipe()
	if err != nil {
		return 0, fmt.Errorf("opening stdin: %w", err)
	}

	stdout, err := command.StdoutPipe()
	if err != nil {
		return 0, fmt.Errorf("opening stdout: %w", err)
	}

	stderr, err := command.StderrPipe()
	if err != nil {
		return 0, fmt.Errorf("opening stderr: %w", err)
	}

	err = command.Start()
	if err != nil {
		return 0, fmt.Errorf("starting: %w", err)
	}

	go func() {
		s.copy(stdin, s.channel, "stdin")
		s.log.CloseAndLog(stdin, "stdin pipe")
	}()

	var copies sync.WaitGroup
	copies.Add(2)

	go func() {
		defer copies.Done()

		s.copy(s.channel, stdout, "stdout")
	}()

	go func() {
		defer copies.Done()

		s.copy(s.channel.Stderr(), stderr, "stderr")
	}()

	copies.Wait()

	err = command.Wait()

	return exitStatusOf(err), nil
}

func (s *session) reply(request *ssh.Request, ok bool) {
	err := request.Reply(ok, nil)
	if err != nil {
		s.log.Debugf("replying to %s request from %s: %s", request.Type, s.user, err)
	}
}

func (s *session) copy(destination io.Writer, source io.Reader, what string) {
	_, err := io.Copy(destination, source)
	if err != nil {
		s.log.Debugf("copying %s for %s: %s", what, s.user, err)
	}
}

func execArguments(payload []byte) ([]string, bool) {
	if len(payload) < 4 {
		return nil, false
	}

	length := binary.BigEndian.Uint32(payload)
	if int(length)+4 > len(payload) {
		return nil, false
	}

	return []string{"-c", string(payload[4 : 4+length])}, true
}

func ptyTerm(payload []byte) string {
	if len(payload) < 4 {
		return ""
	}

	length := binary.BigEndian.Uint32(payload)
	if int(length)+4 > len(payload) {
		return ""
	}

	return string(payload[4 : 4+length])
}

func newPty() (*os.File, *os.File, error) {
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("opening /dev/ptmx: %w", err)
	}

	err = unix.IoctlSetPointerInt(int(ptmx.Fd()), unix.TIOCSPTLCK, 0)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("unlocking pty: %w", err), ptmx.Close())
	}

	number, err := unix.IoctlGetInt(int(ptmx.Fd()), unix.TIOCGPTN)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("getting pty number: %w", err), ptmx.Close())
	}

	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("opening pty slave: %w", err), ptmx.Close())
	}

	return ptmx, slave, nil
}

func setWindowSize(log *logging.Logger, ptmx *os.File, payload []byte) {
	if len(payload) < 4 {
		log.Warnf("pty-req payload is %d bytes, too short for a term string", len(payload))
		return
	}

	termLength := binary.BigEndian.Uint32(payload)
	offset := 4 + int(termLength)

	if len(payload) < offset+8 {
		log.Warnf("pty-req payload is %d bytes, want at least %d for the window size", len(payload), offset+8)
		return
	}

	applyWinsize(log, ptmx, payload[offset:])
}

func resizeWindow(log *logging.Logger, ptmx *os.File, payload []byte) {
	if len(payload) < 8 {
		log.Warnf("window-change payload is %d bytes, want at least 8", len(payload))
		return
	}

	applyWinsize(log, ptmx, payload)
}

func applyWinsize(log *logging.Logger, ptmx *os.File, payload []byte) {
	winsize := &unix.Winsize{
		Col: clampToUint16(binary.BigEndian.Uint32(payload)),
		Row: clampToUint16(binary.BigEndian.Uint32(payload[4:])),
	}

	err := unix.IoctlSetWinsize(int(ptmx.Fd()), unix.TIOCSWINSZ, winsize)
	if err != nil {
		log.Warnf("setting window size to %dx%d: %v", winsize.Col, winsize.Row, err)
	}
}

func clampToUint16(value uint32) uint16 {
	if value > math.MaxUint16 {
		return math.MaxUint16
	}

	return uint16(value)
}

func exitStatusOf(err error) int {
	if err == nil {
		return 0
	}

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return 1
	}

	status, ok := exitErr.Sys().(syscall.WaitStatus)
	if ok && status.Signaled() {
		return 128 + int(status.Signal())
	}

	return exitErr.ExitCode()
}

func exitStatusPayload(status int) []byte {
	payload := make([]byte, 4)
	binary.BigEndian.PutUint32(payload, uint32(status)) //nolint:gosec // Statuses are 0 to 255, or 128 plus a signal number.

	return payload
}
