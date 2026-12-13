package compose

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"os"
	"strings"

	"connectrpc.com/connect"
)

func warnToStderr(format string, args ...any) {
	_, _ = fmt.Fprintf(os.Stderr, "warning: "+format+"\n", args...)
}

func say(format string, args ...any) {
	fmt.Printf(format+"\n", args...)
}

func isNotFound(err error) bool {
	return connect.CodeOf(err) == connect.CodeNotFound
}

func normalizeImageRef(ref string) string {
	remainder := ref
	if !strings.Contains(remainder, ":") {
		remainder += ":latest"
	}

	firstSegment, _, hasPath := strings.Cut(remainder, "/")
	switch {
	case !hasPath:
		return "docker.io/library/" + remainder

	case !strings.Contains(firstSegment, ".") && !strings.Contains(firstSegment, ":"):
		return "docker.io/" + remainder

	default:
		return remainder
	}
}

func listNetworksByName(ctx context.Context, conn *network.ConnectConn) (map[string]bool, []string, error) {
	client := northboundconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	stream, err := client.ListNetworks(ctx, connect.NewRequest(&northbound.ListNetworksRequest{}))
	if err != nil {
		return nil, nil, fmt.Errorf("listing networks: %w", err)
	}
	defer logging.CloseAndLog(ctx, stream, "ListNetworks stream")

	names := map[string]bool{}

	var subnets []string

	for stream.Receive() {
		resp := stream.Msg()

		names[resp.GetName()] = true
		subnets = append(subnets, resp.GetSubnet())
	}

	err = stream.Err()
	if err != nil {
		return nil, nil, fmt.Errorf("receiving networks: %w", err)
	}

	return names, subnets, nil
}

func listVolumesByName(ctx context.Context, conn *network.ConnectConn) (map[string]bool, error) {
	client := northboundconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	stream, err := client.ListVolumes(ctx, connect.NewRequest(&northbound.ListVolumesRequest{}))
	if err != nil {
		return nil, fmt.Errorf("listing volumes: %w", err)
	}
	defer logging.CloseAndLog(ctx, stream, "ListVolumes stream")

	names := map[string]bool{}

	for stream.Receive() {
		resp := stream.Msg()

		names[resp.GetName()] = true
	}

	err = stream.Err()
	if err != nil {
		return nil, fmt.Errorf("receiving volumes: %w", err)
	}

	return names, nil
}

func listImageNames(ctx context.Context, conn *network.ConnectConn) (map[string]bool, error) {
	client := northboundconnect.NewImagesServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	resp, err := client.ListImages(ctx, connect.NewRequest(&northbound.ListImagesRequest{}))
	if err != nil {
		return nil, fmt.Errorf("listing images: %w", err)
	}

	names := map[string]bool{}

	for _, image := range resp.Msg.GetImages() {
		if image.GetType() == northbound.ImageType_IMAGE_TYPE_CONTAINER && image.GetName() != "" {
			names[image.GetName()] = true
		}
	}

	return names, nil
}
