package network

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"connectrpc.com/connect"
	"connectrpc.com/otelconnect"
)

type ConnectConn struct {
	HTTPClient *http.Client
	BaseURL    string
	Options    connect.ClientOption
	transport  *http.Transport
}

func NewConnectConn(rawURL string, tlsConfig *tls.Config) (*ConnectConn, error) {
	if !strings.Contains(rawURL, "://") {
		rawURL = "tcp://" + rawURL
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parsing url: %w", err)
	}

	transport := &http.Transport{}
	protocols := http.Protocols{}

	var baseURL string

	switch u.Scheme {
	case "unix":
		path := u.Path
		transport.DialContext = func(ctx context.Context, _ string, _ string) (net.Conn, error) {
			var dialer net.Dialer

			return dialer.DialContext(ctx, "unix", path)
		}
		baseURL = "http://localhost"

	case "tcp":
		if u.Host == "" {
			return nil, fmt.Errorf("url %q has no host", rawURL)
		}

		baseURL = "http://" + u.Host

	default:
		return nil, fmt.Errorf("unsupported scheme %q in url %q", u.Scheme, rawURL)
	}

	if tlsConfig != nil {
		if u.Scheme != "tcp" {
			return nil, fmt.Errorf("tls is only supported over tcp, not %q", u.Scheme)
		}

		transport.TLSClientConfig = tlsConfig

		protocols.SetHTTP2(true)

		baseURL = "https://" + u.Host
	} else {
		protocols.SetUnencryptedHTTP2(true)
	}

	transport.Protocols = &protocols

	telemetry, err := otelconnect.NewInterceptor()
	if err != nil {
		return nil, fmt.Errorf("creating telemetry interceptor: %w", err)
	}

	return &ConnectConn{
		HTTPClient: &http.Client{Transport: transport},
		BaseURL:    baseURL,
		Options:    connect.WithInterceptors(telemetry),
		transport:  transport,
	}, nil
}

func (c *ConnectConn) Close() error {
	c.transport.CloseIdleConnections()

	return nil
}
