package southbound

import (
	"beanstack/api/controlplane/southbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type InstanceServiceServer struct {
	southbound.UnimplementedInstanceServiceServer
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) NotifyInstanceDeleted(ctx context.Context, req *southbound.NotifyInstanceDeletedRequest) (*southbound.NotifyInstanceDeletedResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, err
	}

	instanceId, err := uuid.Parse(req.InstanceId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.InstanceId, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	instanceFilter := repositories.NewInstanceFilter().WithId(instanceId)

	instance, err := dbContext.Instances().FirstOrNil(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	if instance == nil {
		return &southbound.NotifyInstanceDeletedResponse{}, nil
	}

	nodeFilter := repositories.NewNodeFilter().WithId(instance.GetNodeId())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	node.SetCpuCountReserved(node.GetCpuCountReserved() - instance.GetCpuCount())
	node.SetRamBytesReserved(node.GetRamBytesReserved() - instance.GetRamBytes())
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() - instance.GetDiskBytes())

	dbContext.Nodes().Update(node)
	dbContext.Instances().Delete(instance)

	return &southbound.NotifyInstanceDeletedResponse{}, nil
}
