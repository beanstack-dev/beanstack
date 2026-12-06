package network

import (
	"fmt"
	"net/url"
	"strings"
)

func DialTargetForURL(rawURL string) (string, error) {
	if !strings.Contains(rawURL, "://") {
		return rawURL, nil
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parsing url: %w", err)
	}

	switch u.Scheme {
	case "tcp":
		if u.Host == "" {
			return "", fmt.Errorf("url %q has no host", rawURL)
		}

		return u.Host, nil

	case "unix":
		return rawURL, nil

	default:
		return "", fmt.Errorf("unsupported scheme %q in url %q", u.Scheme, rawURL)
	}
}
