package download

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type AuthenticateHeader struct {
	realm   string
	service string
	scope   string
}

func (h AuthenticateHeader) String() string {
	return fmt.Sprintf("Bearer realm=\"%s\",service=\"%s\",scope=\"%s\"", h.realm, h.service, h.scope)
}

func (h AuthenticateHeader) TokenURL() (string, error) {
	u, err := url.Parse(h.realm)
	if err != nil {
		return "", fmt.Errorf("parsing realm url: %w", err)
	}

	q := u.Query()
	if q.Get("service") == "" {
		q.Set("service", h.service)
	}

	if q.Get("scope") == "" {
		q.Set("scope", h.scope)
	}

	u.RawQuery = q.Encode()

	return u.String(), nil
}

func ParseAuthenticateHeader(header string) (AuthenticateHeader, error) {
	result := AuthenticateHeader{}

	if header == "" {
		return result, errors.New("header is empty")
	}

	if !strings.HasPrefix(header, "Bearer ") {
		return result, fmt.Errorf("header does not start with Bearer: %s", header)
	}

	parts := strings.Split(header[7:], ",")
	for _, part := range parts {
		kv := strings.SplitN(part, "=", 2)
		switch kv[0] {
		case "realm":
			result.realm = strings.ReplaceAll(kv[1], "\"", "")
		case "service":
			result.service = strings.ReplaceAll(kv[1], "\"", "")
		case "scope":
			result.scope = strings.ReplaceAll(kv[1], "\"", "")
		default:
			continue
		}
	}

	return result, nil
}
