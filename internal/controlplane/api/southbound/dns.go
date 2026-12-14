package southbound

import (
	"beanstack/api/controlplane/southbound"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

func (s *InstanceServiceServer) ResolveInstanceName(ctx context.Context, req *connect.Request[southbound.ResolveInstanceNameRequest]) (*connect.Response[southbound.ResolveInstanceNameResponse], error) {
	requestingID, err := uuid.Parse(req.Msg.GetRequestingInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetRequestingInstanceId(), err)
	}

	result, err := mediatr.Send[queries.ResolveInstanceNameResult](ctx, s.mediator(ctx), queries.ResolveInstanceNameQuery{
		RequestingInstanceID: requestingID,
		InstanceName:         req.Msg.GetInstanceName(),
		NetworkName:          req.Msg.GetNetworkName(),
	})
	if err != nil {
		return nil, resolveNameError(err)
	}

	response := &southbound.ResolveInstanceNameResponse{}
	for _, address := range result.Addresses {
		response.Addresses = append(response.Addresses, &southbound.ResolvedInstanceAddress{
			Address:     address.Address,
			NetworkName: address.NetworkName,
		})
	}

	return connect.NewResponse(response), nil
}

func resolveNameError(err error) error {
	switch {
	case errors.Is(err, models.ErrRequestingInstanceNotOnNetwork):
		return connect.NewError(connect.CodeNotFound, models.ErrRequestingInstanceNotOnNetwork)

	case errors.Is(err, models.ErrInstanceNameNotResolved):
		return connect.NewError(connect.CodeNotFound, models.ErrInstanceNameNotResolved)

	default:
		return err
	}
}
