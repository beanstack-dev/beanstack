package api

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/orchestration"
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
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	instance := repositories.NewInstance(
		uuid.MustParse(req.GetInstanceId()),
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetImageInfo().GetUrl(),
		req.GetImageInfo().GetDigest(),
		repositories.InstanceStateRunning,
	)
	err = dbContext.Instances().Insert(ctx, instance)
	if err != nil {
		return nil, fmt.Errorf("inserting instance: %w", err)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	// TODO: start the instance

	orchestrator := ioc.GetDependency[orchestration.Orchestrator](scope)

	go func() {
		err := orchestrator.ReconcileInstance(context.Background(), instance.GetId())
		if err != nil {
			fmt.Printf("failed to reconcile instance: %s\n", err)
		}
	}()

	return &proto.CreateInstanceResponse{}, nil
}

func (s *InstanceServiceServer) DeleteInstance(ctx context.Context, req *proto.DeleteInstanceRequest) (*proto.DeleteInstanceResponse, error) {
	scope := ctx.Value(scopeKey).(*ioc.DependencyProvider)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	instanceFilter := repositories.NewInstanceFilter().WithId(uuid.MustParse(req.InstanceId))
	instance, err := dbContext.Instances().FirstOrNil(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	if instance == nil {
		return &proto.DeleteInstanceResponse{}, nil
	}

	// TODO: implement deletion

	return &proto.DeleteInstanceResponse{}, nil
}
