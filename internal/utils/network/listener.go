package network

import (
	"fmt"
	"net"
	"net/url"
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

	case "tcp", "http", "https":
		listener, err = net.Listen("tcp", u.Host)

	default:
		return nil, fmt.Errorf("unsupported scheme: %s", u.Scheme)
	}

	if err != nil {
		return nil, fmt.Errorf("creating listener: %w", err)
	}

	return listener, nil
}
