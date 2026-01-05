package management

import (
	qemu "beanstack/api/qemumanager"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/random"
	"context"
	"errors"
	"fmt"
	"time"

	proto "beanstack/api/agent/management"

	"github.com/The127/ioc"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type InstanceServiceServer struct {
	proto.UnimplementedInstanceServiceServer
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) CreateInstance(ctx context.Context, req *proto.CreateInstanceRequest) (*proto.CreateInstanceResponse, error) {
	// TODO: check if we have the resources required

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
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
			network = repositories.NewNetwork(vni, fmt.Sprintf("br%d", vni), fmt.Sprintf("vxlan%d", vni))
			dbContext.Networks().Insert(network)
		}

		adapterName := fmt.Sprintf("tap_%s", random.AlphaNumeric(10))
		networkAdapter := repositories.NewNetworkAdapter(instanceId, network.GetId(), adapterName, networkInfo.GetMacAddress())
		dbContext.NetworkAdapters().Insert(networkAdapter)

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
		req.GetCloudInit().Meta,
		req.GetCloudInit().Vendor,
		req.GetCloudInit().User,
		req.GetCloudInit().Network,
		types.InstanceStateRunning,
	)
	dbContext.Instances().Insert(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	r.ReconcileVM(instanceId)

	return &proto.CreateInstanceResponse{}, nil
}

func (s *InstanceServiceServer) DeleteInstance(ctx context.Context, req *proto.DeleteInstanceRequest) (*proto.DeleteInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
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
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().Find(ctx, uuid.MustParse(req.GetInstanceId()))
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetState(types.InstanceStateRunning)
	dbContext.Instances().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving instance: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	r.ReconcileVM(instance.GetId())

	return &proto.StartInstanceResponse{}, nil
}

func (s *InstanceServiceServer) StopInstance(ctx context.Context, req *proto.StopInstanceRequest) (*proto.StopInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().Find(ctx, uuid.MustParse(req.GetInstanceId()))
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetState(types.InstanceStateStopped)
	dbContext.Instances().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving dbcontext: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	r.ReconcileVM(instance.GetId())

	return &proto.StopInstanceResponse{}, nil
}

func (s *InstanceServiceServer) OpenSerialConsole(ctx context.Context, req *proto.OpenSerialConsoleRequest) (*proto.OpenSerialConsoleResponse, error) {
	scope := interceptors.GetScope(ctx)

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(uuid.MustParse(req.InstanceId))

	qemuManagerConn, err := grpc.NewClient(config.C.QemuManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating qemu manager grpc client: %w", err)
	}

	qemuManager := qemu.NewQemuServiceClient(qemuManagerConn)

	_, err = qemuManager.StartTerminalServer(ctx, &qemu.StartTerminalServerRequest{
		InstanceId: req.InstanceId,
	})
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	select {
	case terminalResponse := <-waitChannel:
		return &proto.OpenSerialConsoleResponse{
			Port: int32(terminalResponse.Port),
		}, nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-time.After(time.Second * 5):
		return nil, fmt.Errorf("starting terminal server timed out")
	}
}
