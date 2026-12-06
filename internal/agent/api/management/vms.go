package management

import (
	"beanstack/api/networkmanager"
	"beanstack/api/qemumanager"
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

	proto "beanstack/api/agent/management"
	protoTypes "beanstack/api/types"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type VmServiceServer struct {
	proto.UnimplementedVmServiceServer
}

func NewVmServiceServer() *VmServiceServer {
	return &VmServiceServer{}
}

func (s *VmServiceServer) CreateVm(ctx context.Context, req *proto.CreateVmRequest) (*proto.CreateVmResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vmId, err := uuid.Parse(req.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetVmId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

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
		networkAdapter := repositories.NewVmNetworkAdapter(adapterId, vmId, network.GetId(), adapterKey, networkInfo.GetMacAddress(), networkInfo.GetFixedAddresses(), networkInfo.GetFloatingAddresses(), networkInfo.GetAdapterConfigVersion())
		dbContext.NetworkAdapters().Insert(networkAdapter)

		networkAdapterIds = append(networkAdapterIds, networkAdapter.GetId())
	}

	vm := repositories.NewVm(
		vmId,
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetReadonlyDisk(),
		req.GetImage(),
		networkAdapterIds,
		req.GetCloudInit().GetMeta(),
		req.GetCloudInit().GetVendor(),
		req.GetCloudInit().GetUser(),
		req.GetCloudInit().GetNetwork(),
		types.VmStateStopped,
		req.GetSerialNumber(),
	)

	dbContext.Vms().Insert(vm)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	// TODO: whatever we need
	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.CreateVm(vmId, req.StartImmediately)

	return &proto.CreateVmResponse{}, nil
}

func (s *VmServiceServer) ModifyVm(ctx context.Context, req *proto.ModifyVmRequest) (*proto.ModifyVmResponse, error) {
	panic("implement me")
}

func (s *VmServiceServer) qemuManager() (qemumanager.QemuServiceClient, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(config.C.QemuManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return qemumanager.NewQemuServiceClient(conn), conn, nil
}

func (s *VmServiceServer) networkManager() (networkmanager.NetworkServiceClient, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(config.C.NetworkManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return networkmanager.NewNetworkServiceClient(conn), conn, nil
}

func (s *VmServiceServer) StartVm(ctx context.Context, req *proto.StartVmRequest) (*proto.StartVmResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.VmId))

	realized, err := realizeVolumes(ctx, req.GetVolumes())
	if err != nil {
		return nil, err
	}

	volumes := make([]*qemumanager.VolumeInfo, 0, len(realized))
	for _, volume := range realized {
		if volume.Content != protoTypes.VolumeContent_VolumeContentBlock {
			return nil, fmt.Errorf("a vm can only consume block volumes, got %s", volume.Content)
		}

		volumes = append(volumes, &qemumanager.VolumeInfo{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
	}

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.StartVm(ctx, &qemumanager.StartVmRequest{
		Id:      req.VmId,
		Volumes: volumes,
	})
	if err != nil {
		return nil, err
	}

	return &proto.StartVmResponse{}, nil
}

func (s *VmServiceServer) StopVm(ctx context.Context, req *proto.StopVmRequest) (*proto.StopVmResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.VmId))

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.StopVm(ctx, &qemumanager.StopVmRequest{
		Id: req.VmId,
	})
	if err != nil {
		return nil, err
	}

	return &proto.StopVmResponse{}, nil
}

func (s *VmServiceServer) RestartVm(ctx context.Context, req *proto.RestartVmRequest) (*proto.RestartVmResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.VmId))

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.RestartVm(ctx, &qemumanager.RestartVmRequest{
		Id: req.VmId,
	})
	if err != nil {
		return nil, err
	}

	return &proto.RestartVmResponse{}, nil
}

func (s *VmServiceServer) DeleteVm(ctx context.Context, req *proto.DeleteVmRequest) (*proto.DeleteVmResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.VmId))

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.DeleteVm(ctx, &qemumanager.DeleteVmRequest{
		Id: req.VmId,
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

	vmId, err := uuid.Parse(req.VmId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.VmId, err)
	}

	vm, err := dbContext.Vms().Find(ctx, vmId)
	if errors.Is(err, repositories.ErrVmNotFound) {
		logging.FromContext(ctx).Warnf("vm %s has no agent record, delete is satisfied", req.VmId)
		return &proto.DeleteVmResponse{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("getting vm: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithVmId(vm.GetId()))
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

	dbContext.Vms().Delete(vm)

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
				InstanceId: req.VmId,
				Kind: &protoTypes.InstanceEvent_DeletedEvent{
					DeletedEvent: &protoTypes.InstanceDeletedEvent{},
				},
			},
		},
	})

	return &proto.DeleteVmResponse{}, nil
}

func (s *VmServiceServer) OpenSerialConsole(ctx context.Context, req *proto.OpenVmSerialConsoleRequest) (*proto.OpenVmSerialConsoleResponse, error) {
	scope := interceptors.GetScope(ctx)

	instanceId, err := uuid.Parse(req.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(instanceId)

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.StartTerminalServer(ctx, &qemumanager.StartTerminalServerRequest{
		VmId: req.GetInstanceId(),
	})
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	select {
	case terminalResponse := <-waitChannel:
		return &proto.OpenVmSerialConsoleResponse{
			Port: int32(terminalResponse.Port), //nolint:gosec // TCP ports from a bound listener are at most 65535.
		}, nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-time.After(time.Second * 5):
		return nil, fmt.Errorf("starting terminal server timed out")
	}
}

func (s *VmServiceServer) GetVm(ctx context.Context, req *proto.GetVmRequest) (*proto.GetVmResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vmId, err := uuid.Parse(req.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetVmId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	vm, err := dbContext.Vms().Find(ctx, vmId)
	if err != nil {
		return nil, fmt.Errorf("getting vm: %w", err)
	}

	placementStatus, err := mapPlacementStatus(vm.GetPlacementStatus())
	if err != nil {
		return nil, err
	}

	state, err := mapVmState(vm.GetState())
	if err != nil {
		return nil, err
	}

	return &proto.GetVmResponse{
		PlacementStatus: placementStatus,
		PlacementError:  vm.GetPlacementError(),
		State:           state,
	}, nil
}

func mapVmState(state types.VmState) (proto.InstanceState, error) {
	switch state {
	case types.VmStateRunning:
		return proto.InstanceState_Running, nil
	case types.VmStateStopped:
		return proto.InstanceState_Stopped, nil
	default:
		return 0, fmt.Errorf("unknown vm state: %s", state)
	}
}

func mapPlacementStatus(status repositories.VmPlacementStatus) (proto.VmPlacementStatus, error) {
	switch status {
	case repositories.VmPlacementStatusPending:
		return proto.VmPlacementStatus_Pending, nil
	case repositories.VmPlacementStatusPlaced:
		return proto.VmPlacementStatus_Placed, nil
	case repositories.VmPlacementStatusFailed:
		return proto.VmPlacementStatus_Failed, nil
	default:
		return 0, fmt.Errorf("unknown placement status: %s", status)
	}
}
