package compose

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func warnToStderr(format string, args ...any) {
	_, _ = fmt.Fprintf(os.Stderr, "warning: "+format+"\n", args...)
}

func say(format string, args ...any) {
	fmt.Printf(format+"\n", args...)
}

func dial() (*grpc.ClientConn, error) {
	configManager := config.NewManager()
	_, profile, err := configManager.GetCurrentProfile()
	if err != nil {
		return nil, err
	}

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return conn, nil
}

func isNotFound(err error) bool {
	return status.Code(err) == codes.NotFound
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

func listNetworksByName(ctx context.Context, conn *grpc.ClientConn) (map[string]bool, []string, error) {
	client := northbound.NewNetworkServiceClient(conn)

	stream, err := client.ListNetworks(ctx, &northbound.ListNetworksRequest{})
	if err != nil {
		return nil, nil, fmt.Errorf("listing networks: %w", err)
	}

	names := map[string]bool{}
	var subnets []string

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("receiving networks: %w", err)
		}

		names[resp.GetName()] = true
		subnets = append(subnets, resp.GetSubnet())
	}

	return names, subnets, nil
}

func listVolumesByName(ctx context.Context, conn *grpc.ClientConn) (map[string]bool, error) {
	client := northbound.NewVolumeServiceClient(conn)

	stream, err := client.ListVolumes(ctx, &northbound.ListVolumesRequest{})
	if err != nil {
		return nil, fmt.Errorf("listing volumes: %w", err)
	}

	names := map[string]bool{}
	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("receiving volumes: %w", err)
		}

		names[resp.GetName()] = true
	}

	return names, nil
}

func listImageNames(ctx context.Context, conn *grpc.ClientConn) (map[string]bool, error) {
	client := northbound.NewImagesServiceClient(conn)

	resp, err := client.ListImages(ctx, &northbound.ListImagesRequest{})
	if err != nil {
		return nil, fmt.Errorf("listing images: %w", err)
	}

	names := map[string]bool{}
	for _, image := range resp.GetImages() {
		if image.GetType() == northbound.ImageType_ContainerImage && image.GetName() != "" {
			names[image.GetName()] = true
		}
	}

	return names, nil
}
