package commands

import (
	"context"
	"fmt"
	"math"
	"net"
	"strconv"

	"github.com/mdlayher/vsock"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func Dial() (*grpc.ClientConn, error) {
	switch GlobalFlags.Transport {
	case "tcp":
		conn, err := grpc.NewClient(GlobalFlags.GetNodeAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
		if err != nil {
			return nil, fmt.Errorf("creating grpc client: %w", err)
		}

		return conn, nil

	case "vsock":
		contextId, err := strconv.ParseUint(GlobalFlags.NodeAddress, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("parsing vsock context id %q: %w", GlobalFlags.NodeAddress, err)
		}

		if GlobalFlags.NodePort < 0 || int64(GlobalFlags.NodePort) > math.MaxUint32 {
			return nil, fmt.Errorf("vsock port %d is out of range", GlobalFlags.NodePort)
		}

		port := uint32(GlobalFlags.NodePort)

		conn, err := grpc.NewClient(
			fmt.Sprintf("passthrough:///vsock:%d:%d", contextId, port),
			grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithContextDialer(func(_ context.Context, _ string) (net.Conn, error) {
				vsockConn, err := vsock.Dial(uint32(contextId), port, nil) //nolint:gosec // The context id was parsed with bit size 32.
				if err != nil {
					return nil, fmt.Errorf("dialing vsock %d:%d: %w", contextId, port, err)
				}

				return vsockConn, nil
			}),
			grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		)
		if err != nil {
			return nil, fmt.Errorf("creating grpc client: %w", err)
		}

		return conn, nil

	default:
		return nil, fmt.Errorf("unsupported transport %q", GlobalFlags.Transport)
	}
}
