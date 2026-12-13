package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"
)

const (
	waitPollInterval    = 30 * time.Second
	waitConfirmInterval = 500 * time.Millisecond
	DefaultWaitTimeout  = 5 * time.Minute
)

type placementResult struct {
	status   northbound.ReservationStatus
	errorMsg string
}

func WaitForPlacement(ctx context.Context, conn *network.ConnectConn, client northboundconnect.InstanceServiceClient, identifier string, timeout time.Duration) (northbound.ReservationStatus, string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resultCh := make(chan placementResult, 1)
	wakeCh := make(chan struct{}, 1)

	go pollForPlacement(ctx, client, identifier, wakeCh, resultCh)
	go watchForPlacement(ctx, conn, identifier, wakeCh)

	select {
	case result := <-resultCh:
		return result.status, result.errorMsg, nil
	case <-ctx.Done():
		return 0, "", fmt.Errorf("timed out waiting for instance to be placed: %w", ctx.Err())
	}
}

func FormatReservationStatus(status northbound.ReservationStatus) (string, error) {
	switch status {
	case northbound.ReservationStatus_RESERVATION_STATUS_PENDING:
		return "pending", nil
	case northbound.ReservationStatus_RESERVATION_STATUS_CONFIRMED:
		return "confirmed", nil
	case northbound.ReservationStatus_RESERVATION_STATUS_DISPATCHED:
		return "dispatched", nil
	case northbound.ReservationStatus_RESERVATION_STATUS_PLACED:
		return "placed", nil
	case northbound.ReservationStatus_RESERVATION_STATUS_FAILED:
		return "failed", nil
	default:
		return "", fmt.Errorf("unknown reservation status: %s", status)
	}
}

func pollForPlacement(ctx context.Context, client northboundconnect.InstanceServiceClient, identifier string, wakeCh <-chan struct{}, resultCh chan<- placementResult) {
	interval := waitPollInterval

	for {
		response, err := client.InspectInstance(ctx, connect.NewRequest(&northbound.InspectInstanceRequest{
			Identifier: identifier,
		}))
		if err == nil {
			switch response.Msg.GetReservationStatus() {
			case northbound.ReservationStatus_RESERVATION_STATUS_PLACED:
				resultCh <- placementResult{status: northbound.ReservationStatus_RESERVATION_STATUS_PLACED}
				return
			case northbound.ReservationStatus_RESERVATION_STATUS_FAILED:
				resultCh <- placementResult{status: northbound.ReservationStatus_RESERVATION_STATUS_FAILED, errorMsg: response.Msg.GetReservationError()}
				return
			}
		}

		select {
		case <-ctx.Done():
			return

		case <-time.After(interval):

		case <-wakeCh:
			interval = waitConfirmInterval
		}
	}
}

func watchForPlacement(ctx context.Context, conn *network.ConnectConn, identifier string, wakeCh chan<- struct{}) {
	eventsClient := northboundconnect.NewEventServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	stream := eventsClient.Events(ctx)

	err := stream.Send(nil)
	if err != nil {
		return
	}

	for {
		response, err := stream.Receive()
		if err != nil {
			return
		}

		instanceEvent := response.GetEvent().GetInstanceEvent()
		if instanceEvent.GetInstanceId() != identifier {
			continue
		}

		switch instanceEvent.GetKind().(type) {
		case *types.InstanceEvent_PlacedEvent, *types.InstanceEvent_PlacementFailedEvent:
			wakeCh <- struct{}{}
			return
		}
	}
}
