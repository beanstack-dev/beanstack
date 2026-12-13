package northbound

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
)

type errorInterceptor struct{}

func (errorInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, request connect.AnyRequest) (connect.AnyResponse, error) {
		response, err := next(ctx, request)

		return response, mapErr(err)
	}
}

func (errorInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (errorInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		err := next(ctx, conn)

		return mapErr(err)
	}
}

func mapErr(err error) error {
	var saveChangesError db.SaveChangesError
	switch {
	case errors.Is(err, repositories.ErrInstanceReconciliationStateNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("instance reconciliation state not found"))

	case errors.Is(err, repositories.ErrInstanceNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("instance not found"))

	case errors.Is(err, repositories.ErrNetworkAdapterNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("network adapter not found"))

	case errors.Is(err, repositories.ErrNetworkNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("network not found"))

	case errors.Is(err, repositories.ErrNodeNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("node not found"))

	case errors.Is(err, repositories.ErrPoolNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("pool not found"))

	case errors.Is(err, repositories.ErrImageNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("image not found"))

	case errors.Is(err, repositories.ErrVipNotFound):
		return connect.NewError(connect.CodeNotFound, repositories.ErrVipNotFound)

	case errors.Is(err, repositories.ErrIPAddressNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("ip address not found"))

	case errors.Is(err, repositories.ErrJoinedNodeNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("joined node not found"))

	case errors.Is(err, repositories.ErrInsufficientCapacity):
		return connect.NewError(connect.CodeResourceExhausted, errors.New("no node with sufficient capacity"))

	case errors.Is(err, repositories.ErrVniNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("VNI not found"))

	case errors.Is(err, repositories.ErrVolumeNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("volume not found"))

	case errors.Is(err, repositories.ErrIPAddressContended):
		return connect.NewError(connect.CodeAborted, fmt.Errorf("%s", err.Error()))

	case errors.Is(err, ErrAddressTaken):
		return connect.NewError(connect.CodeAlreadyExists, fmt.Errorf("%s", err.Error()))

	case errors.As(err, &saveChangesError):
		return mapSaveChangesError(err, saveChangesError)

	default:
		return err
	}
}

func mapSaveChangesError(err error, saveChangesError db.SaveChangesError) error {
	switch saveChangesError.Violation.Kind {
	case db.ConstraintUnique:
		return connect.NewError(connect.CodeAlreadyExists, fmt.Errorf("unique constraint violation: %s", err.Error()))

	case db.ConstraintOptimisticLock:
		return connect.NewError(connect.CodeAborted, fmt.Errorf("%s", saveChangesError.Msg))

	case db.ConstraintReferenced:
		return connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("%s is still referenced by other entities: %s", saveChangesError.Table, err.Error()))

	case db.ConstraintForeignKey, db.ConstraintCheck, db.ConstraintNotNull, db.ConstraintUnknown:
		return connect.NewError(connect.CodeInternal, fmt.Errorf("saving changes: %s", err.Error()))

	default:
		return connect.NewError(connect.CodeInternal, fmt.Errorf("saving changes: unknown constraint kind %q: %s", saveChangesError.Violation.Kind, err.Error()))
	}
}
