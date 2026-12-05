package network

import (
	"fmt"
	"net/url"
	"strings"
)

func DialTargetForUrl(rawUrl string) (string, error) {
	if !strings.Contains(rawUrl, "://") {
		return rawUrl, nil
	}

	u, err := url.Parse(rawUrl)
	if err != nil {
		return "", fmt.Errorf("parsing url: %w", err)
	}

	switch u.Scheme {
	case "tcp":
		if u.Host == "" {
			return "", fmt.Errorf("url %q has no host", rawUrl)
		}

		return u.Host, nil

	case "unix":
		return rawUrl, nil

	default:
		return "", fmt.Errorf("unsupported scheme %q in url %q", u.Scheme, rawUrl)
	}
}
