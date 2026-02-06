package network

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

func ReplacePort(addr string, newPort string) (string, error) {
	// Case 1: proper URL (tcp://, http://, unix://, …)
	if strings.Contains(addr, "://") {
		u, err := url.Parse(addr)
		if err != nil {
			return "", fmt.Errorf("parsing url: %w", err)
		}

		host := u.Hostname()
		if host == "" {
			return "", fmt.Errorf("url has no host")
		}

		u.Host = net.JoinHostPort(host, newPort)
		return u.String(), nil
	}

	// Case 2: bare host:port
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("parsing address: %w", err)
	}

	return net.JoinHostPort(host, newPort), nil
}
