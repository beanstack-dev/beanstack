package northbound

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"context"
	"errors"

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
	var (
		saveChangesError db.SaveChangesError
		notAttachable    services.VipNotAttachableError
	)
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

	case errors.Is(err, repositories.ErrPoolNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrPoolNameTaken)

	case errors.Is(err, repositories.ErrPoolIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrPoolIDTaken)

	case errors.Is(err, repositories.ErrVolumeNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrVolumeNameTaken)

	case errors.Is(err, repositories.ErrNetworkNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrNetworkNameTaken)

	case errors.Is(err, repositories.ErrNetworkIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrNetworkIDTaken)

	case errors.Is(err, repositories.ErrInstanceNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrInstanceNameTaken)

	case errors.Is(err, repositories.ErrImageNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrImageNameTaken)

	case errors.Is(err, repositories.ErrVipNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrVipNameTaken)

	case errors.Is(err, repositories.ErrExternalVipAddressTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrExternalVipAddressTaken)

	case errors.Is(err, repositories.ErrNodeMachineIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrNodeMachineIDTaken)

	case errors.Is(err, repositories.ErrNodeAddressTaken):
		return connect.NewError(connect.CodeAlreadyExists, repositories.ErrNodeAddressTaken)

	case errors.Is(err, repositories.ErrIPAddressContended):
		return connect.NewError(connect.CodeAborted, repositories.ErrIPAddressContended)

	case errors.Is(err, repositories.ErrVniContended):
		return connect.NewError(connect.CodeAborted, repositories.ErrVniContended)

	case errors.As(err, &notAttachable):
		return connect.NewError(connect.CodeFailedPrecondition, errors.New(notAttachable.Reason))

	case errors.As(err, &saveChangesError):
		return mapSaveChangesError(err, saveChangesError)

	default:
		return err
	}
}

func mapSaveChangesError(err error, saveChangesError db.SaveChangesError) error {
	switch saveChangesError.Violation.Kind {
	case db.ConstraintOptimisticLock:
		return connect.NewError(connect.CodeAborted, errors.New("concurrent update"))

	case db.ConstraintReferenced:
		return referencedError(err, saveChangesError.Table)

	case db.ConstraintUnique, db.ConstraintForeignKey, db.ConstraintCheck, db.ConstraintNotNull, db.ConstraintUnknown:
		return interceptors.InternalError(err)

	default:
		return interceptors.InternalError(err)
	}
}

func referencedError(err error, table string) error {
	switch table {
	case "nodes":
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("node is still in use"))

	case "images":
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("image is still in use"))

	case "instances":
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("instance is still in use"))

	case "networks":
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("network is still in use"))

	case "network_adapters":
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("network adapter is still in use"))

	case "pools":
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("pool is still in use"))

	default:
		return interceptors.InternalError(err)
	}
}
