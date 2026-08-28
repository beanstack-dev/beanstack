package main

import (
	"beanstack/internal/guestinit/logging"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"
)

const (
	sshListenAddress = ":22"
	hostKeyPath      = "/etc/beanstack/ssh_host_ed25519_key"
	hostKeyMode      = 0o600
)

func runSshd(log *logging.Logger) {
	signer, err := loadOrCreateHostKey(log)
	if err != nil {
		log.Errorf("%v", err)
		os.Exit(1)
	}

	config := &ssh.ServerConfig{
		PublicKeyCallback: authorizeKey,
	}
	config.AddHostKey(signer)

	listener, err := net.Listen("tcp", sshListenAddress)
	if err != nil {
		log.Errorf("listening on %s: %v", sshListenAddress, err)
		os.Exit(1)
	}

	log.Infof("listening on %s", sshListenAddress)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Warnf("accepting: %v", err)
			continue
		}

		go serveConnection(log, conn, config)
	}
}

func loadOrCreateHostKey(log *logging.Logger) (ssh.Signer, error) {
	raw, err := os.ReadFile(hostKeyPath)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("reading %s: %w", hostKeyPath, err)
	}

	if err == nil {
		signer, parseErr := ssh.ParsePrivateKey(raw)
		if parseErr == nil {
			return signer, nil
		}

		log.Warnf("host key at %s is unusable (%v), generating a new one", hostKeyPath, parseErr)
	}

	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generating host key: %w", err)
	}

	encoded, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		return nil, fmt.Errorf("marshaling host key: %w", err)
	}

	err = os.MkdirAll(path.Dir(hostKeyPath), 0o755)
	if err != nil {
		return nil, fmt.Errorf("creating %s: %w", path.Dir(hostKeyPath), err)
	}

	err = writeFileDurable(hostKeyPath, pem.EncodeToMemory(encoded), hostKeyMode)
	if err != nil {
		return nil, err
	}

	log.Infof("generated a host key at %s", hostKeyPath)

	return ssh.NewSignerFromKey(private)
}

func authorizeKey(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
	uid, home, err := lookupUser(conn.User())
	if err != nil {
		return nil, err
	}

	if uid < 0 {
		return nil, fmt.Errorf("unknown user %q", conn.User())
	}

	raw, err := os.ReadFile(path.Join(home, ".ssh", "authorized_keys"))
	if err != nil {
		return nil, fmt.Errorf("reading authorized keys for %s: %w", conn.User(), err)
	}

	presented := key.Marshal()

	for len(raw) > 0 {
		allowed, _, _, rest, err := ssh.ParseAuthorizedKey(raw)
		if err != nil {
			break
		}

		raw = rest

		if string(allowed.Marshal()) == string(presented) {
			return nil, nil
		}
	}

	return nil, fmt.Errorf("no authorized key matched for %s", conn.User())
}

func serveConnection(log *logging.Logger, conn net.Conn, config *ssh.ServerConfig) {
	serverConn, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		log.Warnf("handshake: %v", err)
		return
	}
	defer serverConn.Close()

	go ssh.DiscardRequests(requests)

	for channel := range channels {
		if channel.ChannelType() != "session" {
			channel.Reject(ssh.UnknownChannelType, "only session channels are supported")
			continue
		}

		accepted, sessionRequests, err := channel.Accept()
		if err != nil {
			log.Warnf("accepting channel: %v", err)
			continue
		}

		go serveSession(log, serverConn.User(), accepted, sessionRequests)
	}
}

func serveSession(log *logging.Logger, user string, channel ssh.Channel, requests <-chan *ssh.Request) {
	defer channel.Close()

	var ptmx *os.File
	var slave *os.File

	defer func() {
		if ptmx != nil {
			ptmx.Close()
		}

		if slave != nil {
			slave.Close()
		}
	}()

	for request := range requests {
		switch request.Type {
		case "pty-req":
			opened, openedSlave, err := openPty()
			if err != nil {
				log.Errorf("%v", err)
				request.Reply(false, nil)
				continue
			}

			ptmx = opened
			slave = openedSlave

			setWindowSize(log, ptmx, request.Payload)
			request.Reply(true, nil)

		case "window-change":
			if ptmx != nil {
				resizeWindow(log, ptmx, request.Payload)
			}

			request.Reply(true, nil)

		case "shell":
			request.Reply(true, nil)
			runShell(log, user, channel, ptmx, slave, nil)
			return

		case "exec":
			request.Reply(true, nil)
			runShell(log, user, channel, ptmx, slave, execCommand(request.Payload))
			return

		default:
			request.Reply(false, nil)
		}
	}
}

func execCommand(payload []byte) []string {
	if len(payload) < 4 {
		return nil
	}

	length := binary.BigEndian.Uint32(payload)
	if int(length)+4 > len(payload) {
		return nil
	}

	return []string{"-c", string(payload[4 : 4+length])}
}

func openPty() (*os.File, *os.File, error) {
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

func runShell(log *logging.Logger, user string, channel ssh.Channel, ptmx *os.File, slave *os.File, arguments []string) {
	uid, home, err := lookupUser(user)
	if err != nil || uid < 0 {
		log.Errorf("resolving %s: %v", user, err)
		return
	}

	shell, err := lookupShell(user)
	if err != nil {
		log.Errorf("%v", err)
		return
	}

	command := exec.Command(shell, arguments...)
	command.Dir = home
	command.Env = []string{
		"HOME=" + home,
		"USER=" + user,
		"SHELL=" + shell,
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"TERM=xterm",
	}
	command.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(uid)},
	}

	var status int
	var runErr error

	if slave != nil {
		status, runErr = runOnPty(command, channel, ptmx, slave)
	} else {
		status, runErr = runOnPipes(command, channel)
	}

	if runErr != nil {
		log.Errorf("running %s for %s: %v", shell, user, runErr)
	}

	channel.SendRequest("exit-status", false, exitStatusPayload(status))
}

func runOnPty(command *exec.Cmd, channel ssh.Channel, ptmx *os.File, slave *os.File) (int, error) {
	command.Stdin = slave
	command.Stdout = slave
	command.Stderr = slave
	command.SysProcAttr.Setsid = true
	command.SysProcAttr.Setctty = true
	command.SysProcAttr.Ctty = 0

	err := command.Start()
	if err != nil {
		return 0, fmt.Errorf("starting: %w", err)
	}

	slave.Close()

	go io.Copy(ptmx, channel)
	io.Copy(channel, ptmx)

	err = command.Wait()

	return exitStatusOf(err), nil
}

func runOnPipes(command *exec.Cmd, channel ssh.Channel) (int, error) {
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
		io.Copy(stdin, channel)
		stdin.Close()
	}()

	var copies sync.WaitGroup
	copies.Add(2)

	go func() {
		defer copies.Done()
		io.Copy(channel, stdout)
	}()

	go func() {
		defer copies.Done()
		io.Copy(channel.Stderr(), stderr)
	}()

	copies.Wait()

	err = command.Wait()

	return exitStatusOf(err), nil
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

func lookupShell(name string) (string, error) {
	raw, err := os.ReadFile(passwdPath)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", passwdPath, err)
	}

	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 7 || fields[0] != name {
			continue
		}

		if fields[6] == "" {
			return defaultUserShell, nil
		}

		return fields[6], nil
	}

	return defaultUserShell, nil
}
