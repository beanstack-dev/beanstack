package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type InstanceServiceServer struct {
	northbound.UnimplementedInstanceServiceServer
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) CreateInstance(ctx context.Context, req *northbound.CreateInstanceRequest) (*northbound.CreateInstanceResponse, error) {
	scope := ctx.Value("scope").(*ioc.DependencyProvider)

	dbFactory := ioc.GetDependency[db.Factory](scope)
	tx, err := dbFactory.GetTransaction(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	schedulingFilter := repositories.SchedulingFilter{
		NodePool:        req.GetSchedulingInfo().GetNodePool(),
		SchedulingGroup: req.GetSchedulingInfo().GetGroup(),
		Arch:            req.GetArch(),
		CpuCount:        req.GetMachineSpec().GetCpuCores(),
		RamBytes:        req.GetMachineSpec().GetRamBytes(),
		DiskBytes:       req.GetMachineSpec().GetDiskBytes(),
	}
	_, err = tx.Nodes().FindNodeForScheduling(ctx, schedulingFilter)
	if err != nil {
		return nil, fmt.Errorf("finding node for scheduling: %w", err)
	}

	return &northbound.CreateInstanceResponse{}, nil
}
