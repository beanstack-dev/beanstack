package driver

import (
	"context"
	"fmt"
	"net"
	"net/http"

	chclient "github.com/the127/go-cloud-hypervisor-client"
)

func newChClient(socketPath string) (*chclient.ClientWithResponses, error) {
	httpClient := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", socketPath)
			},
			DisableKeepAlives: true,
		},
	}

	return chclient.NewClientWithResponses("http://localhost/api/v1", chclient.WithHTTPClient(httpClient))
}

func checkResponseStatus(statusCode int, body []byte) error {
	if statusCode >= 300 {
		return fmt.Errorf("cloud-hypervisor api returned %d: %s", statusCode, string(body))
	}

	return nil
}
