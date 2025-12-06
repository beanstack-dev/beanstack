package southbound

import (
	"beanstack/api/controlplane/southbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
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
	scope := ctx.Value(scopeKey).(*ioc.DependencyProvider)

	dbFactory := ioc.GetDependency[db.Factory](scope)
	tx, err := dbFactory.GetTransaction(ctx)
	if err != nil {
		return nil, err
	}

	instanceFilter := repositories.NewInstanceFilter().WithId(uuid.MustParse(req.InstanceId))
	instance, err := tx.Instances().FirstOrNil(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	if instance == nil {
		return &southbound.NotifyInstanceDeletedResponse{}, nil
	}

	nodeFilter := repositories.NewNodeFilter().WithId(instance.GetNodeId())
	node, err := tx.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	node.SetCpuCountReserved(node.GetCpuCountReserved() - instance.GetCpuCount())
	node.SetRamBytesReserved(node.GetRamBytesReserved() - instance.GetRamBytes())
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() - instance.GetDiskBytes())

	err = tx.Nodes().Update(ctx, node)
	if err != nil {
		return nil, fmt.Errorf("updating node: %w", err)
	}

	err = tx.Instances().Delete(ctx, instance)
	if err != nil {
		return nil, fmt.Errorf("deleting instance: %w", err)
	}

	return &southbound.NotifyInstanceDeletedResponse{}, nil
}
