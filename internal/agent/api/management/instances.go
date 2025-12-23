package management

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/random"
	"context"
	"errors"
	"fmt"

	proto "beanstack/api/agent/management"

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

	instanceId := uuid.MustParse(req.GetInstanceId())

	networkAdapterIds := make([]uuid.UUID, 0, len(req.GetNetworks()))

	for _, networkInfo := range req.GetNetworks() {
		vni := int(networkInfo.GetVni())
		network, err := dbContext.Networks().FirstOrNil(ctx, repositories.NewNetworkFilter().WithVni(vni))
		if err != nil {
			return nil, fmt.Errorf("getting network %d from database: %w", vni, err)
		}

		if network == nil {
			network = repositories.NewNetwork(vni, fmt.Sprintf("br_%d", vni), fmt.Sprintf("vxlan_%d", vni))
			err := dbContext.Networks().Insert(ctx, network)
			if err != nil {
				return nil, fmt.Errorf("inserting network: %w", err)
			}
		}

		adapterName := fmt.Sprintf("tap_%s", random.AlphaNumeric(10))

		networkAdapter := repositories.NewNetworkAdapter(instanceId, network.GetId(), adapterName, networkInfo.GetMacAddress())

		err = dbContext.NetworkAdapters().Insert(ctx, networkAdapter)
		if err != nil {
			return nil, fmt.Errorf("inserting network adapter: %w", err)
		}

		networkAdapterIds = append(networkAdapterIds, networkAdapter.GetId())
	}

	instance := repositories.NewInstance(
		instanceId,
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetImageInfo().GetUrl(),
		req.GetImageInfo().GetDigest(),
		networkAdapterIds,
		types.InstanceStateRunning,
	)
	err = dbContext.Instances().Insert(ctx, instance)
	if err != nil {
		return nil, fmt.Errorf("inserting instance: %w", err)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	r.ReconcileVM(instanceId)

	return &proto.CreateInstanceResponse{}, nil
}

func (s *InstanceServiceServer) DeleteInstance(ctx context.Context, req *proto.DeleteInstanceRequest) (*proto.DeleteInstanceResponse, error) {
	scope := ctx.Value(scopeKey).(*ioc.DependencyProvider)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	instance, err := dbContext.Instances().Find(ctx, uuid.MustParse(req.GetInstanceId()))
	if errors.Is(err, repositories.ErrInstanceNotFound) {
		return &proto.DeleteInstanceResponse{}, nil
	} else if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	r.ReconcileVM(instance.GetId())

	return &proto.DeleteInstanceResponse{}, nil
}

func (s *InstanceServiceServer) StartInstance(ctx context.Context, req *proto.StartInstanceRequest) (*proto.StartInstanceResponse, error) {
	scope := ctx.Value(scopeKey).(*ioc.DependencyProvider)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	instance, err := dbContext.Instances().Find(ctx, uuid.MustParse(req.GetInstanceId()))
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetState(types.InstanceStateRunning)

	err = dbContext.Instances().Update(ctx, instance)
	if err != nil {
		return nil, fmt.Errorf("updating instance: %w", err)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving instance: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	r.ReconcileVM(instance.GetId())

	return &proto.StartInstanceResponse{}, nil
}

func (s *InstanceServiceServer) StopInstance(ctx context.Context, req *proto.StopInstanceRequest) (*proto.StopInstanceResponse, error) {
	scope := ctx.Value(scopeKey).(*ioc.DependencyProvider)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	instance, err := dbContext.Instances().Find(ctx, uuid.MustParse(req.GetInstanceId()))
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetState(types.InstanceStateStopped)

	err = dbContext.Instances().Update(ctx, instance)
	if err != nil {
		return nil, fmt.Errorf("updating instance: %w", err)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving dbcontext: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	r.ReconcileVM(instance.GetId())

	return &proto.StopInstanceResponse{}, nil
}
