package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
)

const (
	waitPollInterval   = 30 * time.Second
	DefaultWaitTimeout = 5 * time.Minute
)

type placementResult struct {
	status   string
	errorMsg string
}

func waitForPlacement(ctx context.Context, conn *grpc.ClientConn, client northbound.InstanceServiceClient, identifier string, timeout time.Duration) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resultCh := make(chan placementResult, 2)

	go pollForPlacement(ctx, client, identifier, resultCh)
	go watchForPlacement(ctx, conn, identifier, resultCh)

	select {
	case result := <-resultCh:
		return result.status, result.errorMsg, nil
	case <-ctx.Done():
		return "", "", fmt.Errorf("timed out waiting for instance to be placed: %w", ctx.Err())
	}
}

func pollForPlacement(ctx context.Context, client northbound.InstanceServiceClient, identifier string, resultCh chan<- placementResult) {
	ticker := time.NewTicker(waitPollInterval)
	defer ticker.Stop()

	for {
		response, err := client.InspectInstance(ctx, &northbound.InspectInstanceRequest{
			Identifier: identifier,
		})
		if err == nil {
			switch response.GetReservationStatus() {
			case "placed":
				resultCh <- placementResult{status: "placed"}
				return
			case "failed":
				resultCh <- placementResult{status: "failed", errorMsg: response.GetReservationError()}
				return
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func watchForPlacement(ctx context.Context, conn *grpc.ClientConn, identifier string, resultCh chan<- placementResult) {
	eventsClient := northbound.NewEventServiceClient(conn)
	stream, err := eventsClient.Events(ctx)
	if err != nil {
		return
	}

	for {
		response, err := stream.Recv()
		if err != nil {
			return
		}

		instanceEvent := response.GetEvent().GetInstanceEvent()
		if instanceEvent.GetInstanceId() != identifier {
			continue
		}

		switch kind := instanceEvent.GetKind().(type) {
		case *types.InstanceEvent_PlacedEvent:
			resultCh <- placementResult{status: "placed"}
			return
		case *types.InstanceEvent_PlacementFailedEvent:
			resultCh <- placementResult{status: "failed", errorMsg: kind.PlacementFailedEvent.GetError()}
			return
		}
	}
}
