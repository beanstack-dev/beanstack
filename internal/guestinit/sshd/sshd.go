package sshd

import (
	"beanstack/internal/guestinit/accounts"
	"beanstack/internal/guestinit/durable"
	"beanstack/internal/guestinit/logging"
	"crypto/ed25519"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"path"
	"strings"

	"github.com/The127/go-random"
	"golang.org/x/crypto/ssh"
)

const (
	sshListenAddress = ":22"
	hostKeyPath      = "/etc/beanstack/ssh_host_ed25519_key"
	hostKeyMode      = 0o600
)

func Run(base *logging.Logger, rnd random.Service) {
	log := base.Scoped("sshd")

	signer, err := loadOrCreateHostKey(log, rnd)
	if err != nil {
		log.Errorf("%v", err)
		os.Exit(1)
	}

	config := &ssh.ServerConfig{
		PublicKeyCallback: authorizeKey,
	}
	config.AddHostKey(signer)

	listener, err := net.Listen("tcp", sshListenAddress) //nolint:gosec // Guest sshd answers on every guest interface.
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

func loadOrCreateHostKey(log *logging.Logger, rnd random.Service) (ssh.Signer, error) {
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

	_, private, err := ed25519.GenerateKey(rnd.Reader())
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

	err = durable.WriteFile(hostKeyPath, pem.EncodeToMemory(encoded), hostKeyMode)
	if err != nil {
		return nil, err
	}

	log.Infof("generated a host key at %s", hostKeyPath)

	return ssh.NewSignerFromKey(private)
}

func authorizeKey(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
	account, err := accounts.Lookup(conn.User())
	if err != nil {
		return nil, err
	}

	if account == nil {
		return nil, fmt.Errorf("unknown user %q", conn.User())
	}

	raw, err := os.ReadFile(path.Join(account.Home, ".ssh", "authorized_keys"))
	if err != nil {
		return nil, fmt.Errorf("reading authorized keys for %s: %w", conn.User(), err)
	}

	presented := key.Marshal()

	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		allowed, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
		if err != nil {
			continue
		}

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
	defer log.CloseAndLog(serverConn, "ssh connection")

	go ssh.DiscardRequests(requests)

	for channel := range channels {
		if channel.ChannelType() != "session" {
			err = channel.Reject(ssh.UnknownChannelType, "only session channels are supported")
			if err != nil {
				log.Debugf("rejecting %s channel: %s", channel.ChannelType(), err)
			}

			continue
		}

		accepted, sessionRequests, err := channel.Accept()
		if err != nil {
			log.Warnf("accepting channel: %v", err)
			continue
		}

		s := &session{
			log:     log,
			user:    serverConn.User(),
			channel: accepted,
		}

		go s.serve(sessionRequests)
	}
}
