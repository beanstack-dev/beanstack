package northbound

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"context"
	"errors"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func UnaryErrorInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		resp, err = handler(ctx, req)
		err = mapErr(err)
		return
	}
}

func StreamErrorInterceptor() grpc.StreamServerInterceptor {
	return func(srv interface{}, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		err = handler(srv, stream)
		err = mapErr(err)
		return
	}
}

func mapErr(err error) error {
	var saveChangesError db.SaveChangesError
	switch {
	case errors.Is(err, repositories.ErrInstanceReconciliationStateNotFound):
		return status.Errorf(codes.NotFound, "instance reconciliation state not found")

	case errors.Is(err, repositories.ErrInstanceNotFound):
		return status.Errorf(codes.NotFound, "instance not found")

	case errors.Is(err, repositories.ErrNetworkAdapterNotFound):
		return status.Errorf(codes.NotFound, "network adapter not found")

	case errors.Is(err, repositories.ErrNetworkNotFound):
		return status.Errorf(codes.NotFound, "network not found")

	case errors.Is(err, repositories.ErrNodeNotFound):
		return status.Errorf(codes.NotFound, "node not found")

	case errors.Is(err, repositories.ErrPoolNotFound):
		return status.Errorf(codes.NotFound, "pool not found")

	case errors.Is(err, repositories.ErrImageNotFound):
		return status.Errorf(codes.NotFound, "image not found")

	case errors.Is(err, repositories.ErrIpAddressNotFound):
		return status.Errorf(codes.NotFound, "ip address not found")

	case errors.Is(err, repositories.ErrJoinedNodeNotFound):
		return status.Errorf(codes.NotFound, "joined node not found")

	case errors.Is(err, repositories.ErrInsufficientCapacity):
		return status.Errorf(codes.ResourceExhausted, "no node with sufficient capacity")

	case errors.Is(err, repositories.ErrVniNotFound):
		return status.Errorf(codes.NotFound, "VNI not found")

	case errors.Is(err, repositories.ErrVolumeNotFound):
		return status.Errorf(codes.NotFound, "volume not found")

	case errors.Is(err, repositories.ErrIpAddressContended):
		return status.Errorf(codes.Aborted, "%s", err.Error())

	case errors.Is(err, ErrAddressContended):
		return status.Errorf(codes.Aborted, "%s", err.Error())

	case errors.Is(err, ErrAddressTaken):
		return status.Errorf(codes.AlreadyExists, "%s", err.Error())

	case errors.As(err, &saveChangesError):
		return mapSaveChangesError(err, saveChangesError)

	default:
		return err
	}
}

func mapSaveChangesError(err error, saveChangesError db.SaveChangesError) error {
	switch saveChangesError.Violation.Kind {
	case db.ConstraintUnique:
		return status.Errorf(codes.AlreadyExists, "unique constraint violation: %s", err.Error())

	case db.ConstraintOptimisticLock:
		return status.Errorf(codes.Aborted, "%s", saveChangesError.Msg)

	case db.ConstraintReferenced:
		return status.Errorf(codes.FailedPrecondition, "%s is still referenced by other entities: %s", saveChangesError.Table, err.Error())

	case db.ConstraintForeignKey, db.ConstraintCheck, db.ConstraintNotNull, db.ConstraintUnknown:
		return status.Errorf(codes.Internal, "saving changes: %s", err.Error())

	default:
		return status.Errorf(codes.Internal, "saving changes: unknown constraint kind %q: %s", saveChangesError.Violation.Kind, err.Error())
	}
}
