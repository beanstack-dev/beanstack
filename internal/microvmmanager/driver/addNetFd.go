package driver

import (
	"beanstack/internal/shared/logging"
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"

	chclient "github.com/the127/go-cloud-hypervisor-client"
)

func openMacvtapFd(name string) (*os.File, error) {
	ifIndexBytes, err := os.ReadFile(fmt.Sprintf("/sys/class/net/%s/ifindex", name))
	if err != nil {
		return nil, fmt.Errorf("reading ifindex for %q: %w", name, err)
	}

	tapPath := fmt.Sprintf("/dev/tap%s", strings.TrimSpace(string(ifIndexBytes)))

	fd, err := os.OpenFile(tapPath, os.O_RDWR, 0) //nolint:gosec // The path is the macvtap device node of a beanstack-made link.
	if err != nil {
		return nil, fmt.Errorf("opening %q: %w", tapPath, err)
	}

	return fd, nil
}

func (d *driver) addNetDevice(mac string, tapFd *os.File) error {
	numQueues := 2
	netConfig := chclient.NetConfig{
		Mac:       &mac,
		NumQueues: &numQueues,
	}

	body, err := json.Marshal(netConfig)
	if err != nil {
		return fmt.Errorf("marshaling net config: %w", err)
	}

	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: d.runtimePath(apiSocketFileName), Net: "unix"})
	if err != nil {
		return fmt.Errorf("dialing api socket: %w", err)
	}
	defer logging.CloseAndLog(context.Background(), conn, "cloud-hypervisor api socket")

	requestLine := []byte("PUT /api/v1/vm.add-net HTTP/1.1\r\nHost: localhost\r\nAccept: */*\r\n")
	oob := syscall.UnixRights(int(tapFd.Fd()))

	if _, _, err := conn.WriteMsgUnix(requestLine, oob, nil); err != nil {
		return fmt.Errorf("sending add-net request with fd: %w", err)
	}

	if _, err := fmt.Fprintf(conn, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return fmt.Errorf("writing headers: %w", err)
	}

	if _, err := conn.Write(body); err != nil {
		return fmt.Errorf("writing body: %w", err)
	}

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return fmt.Errorf("reading response: %w", err)
	}
	defer logging.CloseAndLog(context.Background(), resp.Body, "cloud-hypervisor api response body")

	respBody := make([]byte, resp.ContentLength)
	if resp.ContentLength > 0 {
		if _, err := io.ReadFull(resp.Body, respBody); err != nil {
			return fmt.Errorf("reading response body: %w", err)
		}
	}

	return checkResponseStatus(resp.StatusCode, respBody)
}
