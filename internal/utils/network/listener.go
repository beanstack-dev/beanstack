package network

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"

	"github.com/mdlayher/vsock"
)

func ListenerForURL(rawURL string) (net.Listener, error) {
	var (
		err      error
		listener net.Listener
	)

	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parsing url: %w", err)
	}

	switch u.Scheme {
	case "unix":
		listener, err = net.Listen("unix", u.Path)
		if err != nil {
			return nil, fmt.Errorf("creating unix socket listener: %w", err)
		}

		err := os.Chmod(u.Path, 0o777) //nolint:gosec // The terminal server runs as a DynamicUser and reaches the agent's terminal socket.
		if err != nil {
			_ = listener.Close()
			return nil, fmt.Errorf("changing permissions on unix socket path: %w", err)
		}

	case "tcp", "http", "https":
		listener, err = net.Listen("tcp", u.Host)
		if err != nil {
			return nil, fmt.Errorf("creating tcp listener: %w", err)
		}

	case "vsock":
		port, err := strconv.ParseUint(u.Port(), 10, 32)
		if err != nil {
			return nil, fmt.Errorf("parsing vsock port in %q: %w", rawURL, err)
		}

		contextID, err := vsockContextID(u.Hostname())
		if err != nil {
			return nil, fmt.Errorf("resolving vsock context id in %q: %w", rawURL, err)
		}

		listener, err = vsock.ListenContextID(contextID, uint32(port), nil)
		if err != nil {
			return nil, fmt.Errorf("creating vsock listener: %w", err)
		}

	default:
		return nil, fmt.Errorf("unsupported scheme: %s", u.Scheme)
	}

	return listener, nil
}

func vsockContextID(host string) (uint32, error) {
	if host == "" {
		contextID, err := vsock.ContextID()
		if err != nil {
			return 0, fmt.Errorf("getting local context id: %w", err)
		}

		return contextID, nil
	}

	contextID, err := strconv.ParseUint(host, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("parsing context id: %w", err)
	}

	return uint32(contextID), nil
}
