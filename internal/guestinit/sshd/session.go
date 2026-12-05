package sshd

import (
	"beanstack/internal/guestinit/accounts"
	"beanstack/internal/guestinit/logging"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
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
	defer s.channel.Close()
	defer s.closePty()

	for request := range requests {
		switch request.Type {
		case "pty-req":
			request.Reply(s.attachPty(request.Payload), nil)

		case "window-change":
			s.resize(request.Payload)
			request.Reply(true, nil)

		case "shell":
			s.handleStart(request, nil)

		case "exec":
			arguments, ok := execArguments(request.Payload)
			if !ok {
				s.log.Warnf("exec request with a malformed payload from %s", s.user)
				request.Reply(false, nil)

				continue
			}

			s.handleStart(request, arguments)

		default:
			request.Reply(false, nil)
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
		s.ptmx.Close()
	}

	if s.slave != nil {
		s.slave.Close()
	}
}

func (s *session) handleStart(request *ssh.Request, arguments []string) {
	if s.started {
		request.Reply(false, nil)
		return
	}

	s.started = true

	request.Reply(true, nil)

	go func() {
		s.run(arguments)
		s.channel.Close()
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

	command := exec.Command(shell, arguments...)
	command.Dir = account.Home
	command.Env = []string{
		"HOME=" + account.Home,
		"USER=" + s.user,
		"SHELL=" + shell,
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"TERM=" + term,
	}
	command.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: uint32(account.Uid), Gid: uint32(account.Gid)},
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

	s.channel.SendRequest("exit-status", false, exitStatusPayload(status))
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

	s.slave.Close()

	go io.Copy(s.ptmx, s.channel)

	io.Copy(s.channel, s.ptmx)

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
		io.Copy(stdin, s.channel)
		stdin.Close()
	}()

	var copies sync.WaitGroup
	copies.Add(2)

	go func() {
		defer copies.Done()

		io.Copy(s.channel, stdout)
	}()

	go func() {
		defer copies.Done()

		io.Copy(s.channel.Stderr(), stderr)
	}()

	copies.Wait()

	err = command.Wait()

	return exitStatusOf(err), nil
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
		ptmx.Close()
		return nil, nil, fmt.Errorf("unlocking pty: %w", err)
	}

	number, err := unix.IoctlGetInt(int(ptmx.Fd()), unix.TIOCGPTN)
	if err != nil {
		ptmx.Close()
		return nil, nil, fmt.Errorf("getting pty number: %w", err)
	}

	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		ptmx.Close()
		return nil, nil, fmt.Errorf("opening pty slave: %w", err)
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
		Col: uint16(binary.BigEndian.Uint32(payload)),
		Row: uint16(binary.BigEndian.Uint32(payload[4:])),
	}

	err := unix.IoctlSetWinsize(int(ptmx.Fd()), unix.TIOCSWINSZ, winsize)
	if err != nil {
		log.Warnf("setting window size to %dx%d: %v", winsize.Col, winsize.Row, err)
	}
}

func exitStatusOf(err error) int {
	if err == nil {
		return 0
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}

	return 1
}

func exitStatusPayload(status int) []byte {
	payload := make([]byte, 4)
	binary.BigEndian.PutUint32(payload, uint32(status))

	return payload
}
