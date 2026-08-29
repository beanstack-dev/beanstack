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
	status   northbound.ReservationStatus
	errorMsg string
}

func WaitForPlacement(ctx context.Context, conn *grpc.ClientConn, client northbound.InstanceServiceClient, identifier string, timeout time.Duration) (northbound.ReservationStatus, string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resultCh := make(chan placementResult, 2)

	go pollForPlacement(ctx, client, identifier, resultCh)
	go watchForPlacement(ctx, conn, identifier, resultCh)

	select {
	case result := <-resultCh:
		return result.status, result.errorMsg, nil
	case <-ctx.Done():
		return 0, "", fmt.Errorf("timed out waiting for instance to be placed: %w", ctx.Err())
	}
}

func FormatReservationStatus(status northbound.ReservationStatus) (string, error) {
	switch status {
	case northbound.ReservationStatus_ReservationPending:
		return "pending", nil
	case northbound.ReservationStatus_ReservationConfirmed:
		return "confirmed", nil
	case northbound.ReservationStatus_ReservationDispatched:
		return "dispatched", nil
	case northbound.ReservationStatus_ReservationPlaced:
		return "placed", nil
	case northbound.ReservationStatus_ReservationFailed:
		return "failed", nil
	default:
		return "", fmt.Errorf("unknown reservation status: %s", status)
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
			case northbound.ReservationStatus_ReservationPlaced:
				resultCh <- placementResult{status: northbound.ReservationStatus_ReservationPlaced}
				return
			case northbound.ReservationStatus_ReservationFailed:
				resultCh <- placementResult{status: northbound.ReservationStatus_ReservationFailed, errorMsg: response.GetReservationError()}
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
			resultCh <- placementResult{status: northbound.ReservationStatus_ReservationPlaced}
			return
		case *types.InstanceEvent_PlacementFailedEvent:
			resultCh <- placementResult{status: northbound.ReservationStatus_ReservationFailed, errorMsg: kind.PlacementFailedEvent.GetError()}
			return
		}
	}
}
