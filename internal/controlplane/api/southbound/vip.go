package southbound

import (
	"beanstack/api/controlplane/southbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

func (s *InstanceServiceServer) ClaimVip(ctx context.Context, req *connect.Request[southbound.ClaimVipRequest]) (*connect.Response[southbound.ClaimVipResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	requestingID, err := uuid.Parse(req.Msg.GetRequestingInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetRequestingInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", requestingID, "vip", req.Msg.GetIdentifier()))

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(requestingID))
	if err != nil {
		return nil, fmt.Errorf("getting requesting instance: %w", err)
	}

	vip, err := services.ResolveVip(ctx, scope, dbContext, req.Msg.GetIdentifier())
	if err != nil {
		return nil, claimError(ctx, err)
	}

	taken, err := services.AttachVipToInstance(ctx, scope, dbContext, vip, instance, true)
	if err != nil {
		return nil, claimError(ctx, err)
	}

	logging.FromContext(ctx).Infof("instance %s claimed vip %s (taken: %t)", instance.GetName(), *vip.GetName(), taken)

	return connect.NewResponse(&southbound.ClaimVipResponse{
		Taken:   taken,
		Address: vip.GetAddress(),
	}), nil
}

func claimError(ctx context.Context, err error) error {
	var (
		saveChangesError db.SaveChangesError
		notAttachable    services.VipNotAttachableError
	)

	switch {
	case errors.Is(err, repositories.ErrVipNotFound), errors.Is(err, repositories.ErrIPAddressNotFound), errors.As(err, &notAttachable):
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
