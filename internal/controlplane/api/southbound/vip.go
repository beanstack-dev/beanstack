package southbound

import (
	"beanstack/api/controlplane/southbound"
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

func (s *InstanceServiceServer) ClaimVip(ctx context.Context, req *connect.Request[southbound.ClaimVipRequest]) (*connect.Response[southbound.ClaimVipResponse], error) {
	requestingID, err := uuid.Parse(req.Msg.GetRequestingInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetRequestingInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", requestingID, "vip", req.Msg.GetIdentifier()))

	result, err := mediatr.Send[commands.ClaimVipResult](ctx, s.mediator(ctx), commands.ClaimVipCommand{
		RequestingInstanceID: requestingID,
		Identifier:           req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, claimError(ctx, err)
	}

	return connect.NewResponse(&southbound.ClaimVipResponse{
		Taken:   result.Taken,
		Address: result.Address,
	}), nil
}

func claimError(ctx context.Context, err error) error {
	var saveChangesError db.SaveChangesError

	switch {
	case errors.Is(err, models.ErrVipNotFound),
		errors.Is(err, models.ErrIPAddressNotFound),
		errors.Is(err, models.ErrExternalVipNotAttachable),
		errors.Is(err, models.ErrVipOnContainer),
		errors.Is(err, models.ErrInstanceNotPlaced),
		errors.Is(err, models.ErrInstanceHasNoAdapterOnVipNetwork),
		errors.Is(err, models.ErrVipHeldByAnotherInstance):
		logging.FromContext(ctx).Infof("refusing claim: %s", err)
		return connect.NewError(connect.CodeNotFound, errors.New("vip not found"))

	case errors.As(err, &saveChangesError) && saveChangesError.Violation.Kind == db.ConstraintOptimisticLock:
		logging.FromContext(ctx).Infof("claim lost a concurrent update: %s", err)
		return connect.NewError(connect.CodeAborted, errors.New("the vip changed while claiming it, retry"))

	default:
		logging.FromContext(ctx).Errorf("claiming vip failed: %s", err)
		return connect.NewError(connect.CodeInternal, errors.New("claiming the vip failed"))
	}
}
