package southbound

import (
	"beanstack/api/controlplane/southbound"
	"beanstack/api/controlplane/southbound/southboundconnect"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type InstanceServiceServer struct {
	southboundconnect.UnimplementedInstanceServiceHandler
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) NotifyInstanceDeleted(ctx context.Context, req *connect.Request[southbound.NotifyInstanceDeletedRequest]) (*connect.Response[southbound.NotifyInstanceDeletedResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, err
	}

	instanceID, err := uuid.Parse(req.Msg.InstanceId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.InstanceId, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	instanceFilter := repositories.NewInstanceFilter().WithID(instanceID)

	instance, err := dbContext.Instances().FirstOrNil(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	if instance == nil {
		return connect.NewResponse(&southbound.NotifyInstanceDeletedResponse{}), nil
	}

	nodeFilter := repositories.NewNodeFilter().WithID(instance.GetNodeID())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	node.SetCPUCountReserved(node.GetCPUCountReserved() - instance.GetCPUCount())
	node.SetRAMBytesReserved(node.GetRAMBytesReserved() - instance.GetRAMBytes())
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() - instance.GetDiskBytes())

	dbContext.Nodes().Update(node)
	dbContext.Instances().Delete(instance)

	return connect.NewResponse(&southbound.NotifyInstanceDeletedResponse{}), nil
}
