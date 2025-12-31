package southbound

import (
	"beanstack/api/controlplane/southbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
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

	instanceFilter := repositories.NewInstanceFilter().WithId(uuid.MustParse(req.InstanceId))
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
