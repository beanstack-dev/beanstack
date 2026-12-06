package commands

import (
	"beanstack/internal/utils/network"
	"fmt"
	"math"
	"strconv"
)

func Dial() (*network.ConnectConn, error) {
	var address string

	switch GlobalFlags.Transport {
	case "tcp":
		address = GlobalFlags.GetNodeAddress()

	case "vsock":
		contextID, err := strconv.ParseUint(GlobalFlags.NodeAddress, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("parsing vsock context id %q: %w", GlobalFlags.NodeAddress, err)
		}

		if GlobalFlags.NodePort < 0 || int64(GlobalFlags.NodePort) > math.MaxUint32 {
			return nil, fmt.Errorf("vsock port %d is out of range", GlobalFlags.NodePort)
		}

		address = fmt.Sprintf("vsock://%d:%d", contextID, GlobalFlags.NodePort)

	default:
		return nil, fmt.Errorf("unsupported transport %q", GlobalFlags.Transport)
	}

	conn, err := network.NewConnectConn(address, nil)
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
	}

	return conn, nil
}
