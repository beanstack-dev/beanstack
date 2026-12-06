package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/microvmmanager"
	"beanstack/api/networkmanager"
	protoTypes "beanstack/api/types"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/random"
	"context"
	"errors"
	"fmt"
	"time"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type MicroVmServiceServer struct {
	proto.UnimplementedMicroVmServiceServer
}

func NewMicroVmServiceServer() *MicroVmServiceServer {
	return &MicroVmServiceServer{}
}

func (s *MicroVmServiceServer) CreateMicroVm(ctx context.Context, req *proto.CreateMicroVmRequest) (*proto.CreateMicroVmResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microVmId, err := uuid.Parse(req.GetMicroVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetMicroVmId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", microVmId))

	networkAdapterIds := make([]uuid.UUID, 0, len(req.GetNetworks()))

	for _, networkInfo := range req.GetNetworks() {
		network, err := resolveNetwork(ctx, dbContext, networkInfo)
		if err != nil {
			return nil, fmt.Errorf("resolving network: %w", err)
		}

		adapterId, err := uuid.Parse(networkInfo.GetAdapterId())
		if err != nil {
			return nil, fmt.Errorf("invalid adapter id %q: %w", networkInfo.GetAdapterId(), err)
		}

		adapterKey := random.AlphaNumeric(netdev.KeyLength)
		networkAdapter := repositories.NewMicroVmNetworkAdapter(adapterId, microVmId, network.GetId(), adapterKey, networkInfo.GetMacAddress(), networkInfo.GetFixedAddresses(), networkInfo.GetFloatingAddresses(), networkInfo.GetAdapterConfigVersion())
		dbContext.NetworkAdapters().Insert(networkAdapter)

		networkAdapterIds = append(networkAdapterIds, networkAdapter.GetId())
	}

	initMode, err := initModeOf(req.GetInitMode())
	if err != nil {
		return nil, err
	}

	microVm := repositories.NewMicroVm(
		microVmId,
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetReadonlyDisk(),
		req.GetImage(),
		networkAdapterIds,
		req.GetKernel(),
		initMode,
		req.GetCloudInit().GetMeta(),
		req.GetCloudInit().GetVendor(),
		req.GetCloudInit().GetUser(),
		req.GetCloudInit().GetNetwork(),
		req.GetImageMetadata(),
		types.MicroVmStateStopped,
		req.GetSerialNumber(),
	)

	dbContext.MicroVms().Insert(microVm)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.CreateMicroVm(microVmId, req.GetStartImmediately())

	return &proto.CreateMicroVmResponse{}, nil
}

func initModeOf(mode protoTypes.InitMode) (repositories.InitMode, error) {
	switch mode {
	case protoTypes.InitMode_InitImage:
		return repositories.InitModeImage, nil

	case protoTypes.InitMode_InitBeanstack:
		return repositories.InitModeBeanstack, nil

	default:
		return "", fmt.Errorf("unknown init mode: %s", mode)
	}
}

func (s *MicroVmServiceServer) ModifyMicroVm(ctx context.Context, req *proto.ModifyMicroVmRequest) (*proto.ModifyMicroVmResponse, error) {
	panic("implement me")
}

func (s *MicroVmServiceServer) microVmManager() (microvmmanager.MicroVmServiceClient, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(config.C.MicroVmManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return microvmmanager.NewMicroVmServiceClient(conn), conn, nil
}

func (s *MicroVmServiceServer) networkManager() (networkmanager.NetworkServiceClient, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(config.C.NetworkManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return networkmanager.NewNetworkServiceClient(conn), conn, nil
}

func (s *MicroVmServiceServer) StartMicroVm(ctx context.Context, req *proto.StartMicroVmRequest) (*proto.StartMicroVmResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", req.MicroVmId))

	realized, err := realizeVolumes(ctx, req.GetVolumes())
	if err != nil {
		return nil, err
	}

	volumes := make([]*microvmmanager.VolumeInfo, 0, len(realized))
	for _, volume := range realized {
		if volume.Content != protoTypes.VolumeContent_VolumeContentBlock {
			return nil, fmt.Errorf("a microvm can only consume block volumes, got %s", volume.Content)
		}

		volumes = append(volumes, &microvmmanager.VolumeInfo{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
	}

	microVmManager, microVmManagerConn, err := s.microVmManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, microVmManagerConn, "microvm manager connection")

	_, err = microVmManager.StartVm(ctx, &microvmmanager.StartVmRequest{
		Id:      req.MicroVmId,
		Volumes: volumes,
	})
	if err != nil {
		return nil, err
	}

	return &proto.StartMicroVmResponse{}, nil
}

func (s *MicroVmServiceServer) StopMicroVm(ctx context.Context, req *proto.StopMicroVmRequest) (*proto.StopMicroVmResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", req.MicroVmId))

	microVmManager, microVmManagerConn, err := s.microVmManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, microVmManagerConn, "microvm manager connection")

	_, err = microVmManager.StopVm(ctx, &microvmmanager.StopVmRequest{
		Id: req.MicroVmId,
	})
	if err != nil {
		return nil, err
	}

	return &proto.StopMicroVmResponse{}, nil
}

func (s *MicroVmServiceServer) RestartMicroVm(ctx context.Context, req *proto.RestartMicroVmRequest) (*proto.RestartMicroVmResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", req.MicroVmId))

	microVmManager, microVmManagerConn, err := s.microVmManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, microVmManagerConn, "microvm manager connection")

	_, err = microVmManager.RestartVm(ctx, &microvmmanager.RestartVmRequest{
		Id: req.MicroVmId,
	})
	if err != nil {
		return nil, err
	}

	return &proto.RestartMicroVmResponse{}, nil
}

func (s *MicroVmServiceServer) DeleteMicroVm(ctx context.Context, req *proto.DeleteMicroVmRequest) (*proto.DeleteMicroVmResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", req.MicroVmId))

	microVmManager, microVmManagerConn, err := s.microVmManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, microVmManagerConn, "microvm manager connection")

	_, err = microVmManager.DeleteVm(ctx, &microvmmanager.DeleteVmRequest{
		Id: req.MicroVmId,
	})
	if err != nil {
		return nil, err
	}

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microvmId, err := uuid.Parse(req.MicroVmId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.MicroVmId, err)
	}

	microVm, err := dbContext.MicroVms().Find(ctx, microvmId)
	if errors.Is(err, repositories.ErrMicroVmNotFound) {
		logging.FromContext(ctx).Warnf("microvm %s has no agent record, delete is satisfied", req.MicroVmId)
		return &proto.DeleteMicroVmResponse{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("getting microvm: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithMicroVmId(microVm.GetId()))
	if err != nil {
		return nil, fmt.Errorf("getting network adapters: %w", err)
	}

	networkManager, networkManagerConn, err := s.networkManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkIds := make([]uuid.UUID, 0, len(adapters))

	for _, adapter := range adapters {
		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
		if err != nil {
			return nil, fmt.Errorf("getting network of adapter %s: %w", adapter.GetAdapterKey(), err)
		}

		err = reconciler.RemoveNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_MACVTAP)
		if err != nil {
			return nil, fmt.Errorf("calling network manager to remove adapter: %w", err)
		}

		networkIds = append(networkIds, adapter.GetNetworkId())
		dbContext.NetworkAdapters().Delete(adapter)
	}

	dbContext.MicroVms().Delete(microVm)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.RemoveUnusedNetworks(networkIds)

	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)
	events.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(time.Now().UnixMilli()),
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.MicroVmId,
				Kind: &protoTypes.InstanceEvent_DeletedEvent{
					DeletedEvent: &protoTypes.InstanceDeletedEvent{},
				},
			},
		},
	})

	return &proto.DeleteMicroVmResponse{}, nil
}

func (s *MicroVmServiceServer) OpenSerialConsole(ctx context.Context, req *proto.OpenMicrovmSerialConsoleRequest) (*proto.OpenMicrovmSerialConsoleResponse, error) {
	scope := interceptors.GetScope(ctx)

	instanceId, err := uuid.Parse(req.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(instanceId)

	microVmManager, microVmManagerConn, err := s.microVmManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, microVmManagerConn, "microvm manager connection")

	_, err = microVmManager.StartTerminalServer(ctx, &microvmmanager.StartTerminalServerRequest{
		VmId: req.GetInstanceId(),
	})
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	select {
	case terminalResponse := <-waitChannel:
		return &proto.OpenMicrovmSerialConsoleResponse{
			Port: int32(terminalResponse.Port), //nolint:gosec // TCP ports from a bound listener are at most 65535.
		}, nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-time.After(time.Second * 5):
		return nil, fmt.Errorf("starting terminal server timed out")
	}
}

func (s *MicroVmServiceServer) GetMicroVm(ctx context.Context, req *proto.GetMicroVmRequest) (*proto.GetMicroVmResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microVmId, err := uuid.Parse(req.GetMicroVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetMicroVmId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", microVmId))

	microVm, err := dbContext.MicroVms().Find(ctx, microVmId)
	if err != nil {
		return nil, fmt.Errorf("getting microvm: %w", err)
	}

	placementStatus, err := mapMicroVmPlacementStatus(microVm.GetPlacementStatus())
	if err != nil {
		return nil, err
	}

	state, err := mapMicroVmState(microVm.GetState())
	if err != nil {
		return nil, err
	}

	return &proto.GetMicroVmResponse{
		PlacementStatus: placementStatus,
		PlacementError:  microVm.GetPlacementError(),
		State:           state,
	}, nil
}

func mapMicroVmState(state types.MicroVmState) (proto.InstanceState, error) {
	switch state {
	case types.MicroVmStateRunning:
		return proto.InstanceState_Running, nil
	case types.MicroVmStateStopped:
		return proto.InstanceState_Stopped, nil
	default:
		return 0, fmt.Errorf("unknown microvm state: %s", state)
	}
}

func mapMicroVmPlacementStatus(status repositories.MicroVmPlacementStatus) (proto.VmPlacementStatus, error) {
	switch status {
	case repositories.MicroVmPlacementStatusPending:
		return proto.VmPlacementStatus_Pending, nil
	case repositories.MicroVmPlacementStatusPlaced:
		return proto.VmPlacementStatus_Placed, nil
	case repositories.MicroVmPlacementStatusFailed:
		return proto.VmPlacementStatus_Failed, nil
	default:
		return 0, fmt.Errorf("unknown placement status: %s", status)
	}
}
