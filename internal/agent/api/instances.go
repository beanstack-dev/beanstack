package api

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"context"
	"fmt"

	proto "beanstack/api/agent"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type InstanceServiceServer struct {
	proto.UnimplementedInstanceServiceServer
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) CreateInstance(ctx context.Context, req *proto.CreateInstanceRequest) (*proto.CreateInstanceResponse, error) {
	// TODO: check if we have the resources required

	scope := ctx.Value(scopeKey).(*ioc.DependencyProvider)
	dbFactory := ioc.GetDependency[db.Context](scope)

	tx, err := dbFactory.GetTransaction(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	instance := repositories.NewInstance(
		uuid.MustParse(req.InstanceId),
		req.MachineSpec.CpuCores,
		req.MachineSpec.RamBytes,
		req.MachineSpec.DiskBytes,
	)
	err = tx.Instances().Insert(ctx, instance)
	if err != nil {
		return nil, fmt.Errorf("inserting instance: %w", err)
	}

	err = dbFactory.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &proto.CreateInstanceResponse{}, nil
}

func (s *InstanceServiceServer) DeleteInstance(ctx context.Context, req *proto.DeleteInstanceRequest) (*proto.DeleteInstanceResponse, error) {
	scope := ctx.Value(scopeKey).(*ioc.DependencyProvider)
	dbFactory := ioc.GetDependency[db.Context](scope)

	tx, err := dbFactory.GetTransaction(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	instanceFilter := repositories.NewInstanceFilter().WithId(uuid.MustParse(req.InstanceId))
	instance, err := tx.Instances().FirstOrNil(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	if instance == nil {
		return &proto.DeleteInstanceResponse{}, nil
	}

	// TODO: implement deletion

	return &proto.DeleteInstanceResponse{}, nil
}
