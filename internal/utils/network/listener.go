package network

import (
	"fmt"
	"net"
	"net/url"
)

func ListenerForUrl(rawUrl string) (net.Listener, error) {
	u, err := url.Parse(rawUrl)
	if err != nil {
		return nil, fmt.Errorf("parsing url: %w", err)
	}

	listener, err := net.Listen(u.Scheme, u.Host)
	if err != nil {
		return nil, fmt.Errorf("creating listener: %w", err)
	}

	return listener, nil
}
