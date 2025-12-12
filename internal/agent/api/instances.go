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
	scope := ctx.Value(scopeKey).(*ioc.DependencyProvider)
	dbFactory := ioc.GetDependency[db.Factory](scope)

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

	return &proto.CreateInstanceResponse{}, nil
}

func (s *InstanceServiceServer) DeleteInstance(ctx context.Context, req *proto.DeleteInstanceRequest) (*proto.DeleteInstanceResponse, error) {
	return &proto.DeleteInstanceResponse{}, nil
}
