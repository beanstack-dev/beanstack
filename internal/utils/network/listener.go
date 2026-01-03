package network

import (
	"fmt"
	"net"
	"net/url"
	"os"
)

func ListenerForUrl(rawUrl string) (net.Listener, error) {
	var err error
	var listener net.Listener

	u, err := url.Parse(rawUrl)
	if err != nil {
		return nil, fmt.Errorf("parsing url: %w", err)
	}

	switch u.Scheme {
	case "unix":
		listener, err = net.Listen("unix", u.Path)
		if err != nil {
			return nil, fmt.Errorf("creating unix socket listener: %w", err)
		}

		err := os.Chmod(u.Path, 0777)
		if err != nil {
			_ = listener.Close()
			return nil, fmt.Errorf("changing permissions on unix socket path: %w", err)
		}

	case "tcp", "http", "https":
		listener, err = net.Listen("tcp", u.Host)
		if err != nil {
			return nil, fmt.Errorf("creating tcp listener: %w", err)
		}

	default:
		return nil, fmt.Errorf("unsupported scheme: %s", u.Scheme)
	}

	return listener, nil
}
