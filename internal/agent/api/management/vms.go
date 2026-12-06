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

	"github.com/The127/go-clock"

	proto "beanstack/api/agent/management"
	protoTypes "beanstack/api/types"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type VMServiceServer struct {
	proto.UnimplementedVmServiceServer
}

func NewVMServiceServer() *VMServiceServer {
	return &VMServiceServer{}
}

func (s *VMServiceServer) CreateVM(ctx context.Context, req *proto.CreateVMRequest) (*proto.CreateVMResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vmID, err := uuid.Parse(req.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetVmId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	networkAdapterIDs := make([]uuid.UUID, 0, len(req.GetNetworks()))

	for _, networkInfo := range req.GetNetworks() {
		network, err := resolveNetwork(ctx, dbContext, networkInfo)
		if err != nil {
			return nil, fmt.Errorf("resolving network: %w", err)
		}

		adapterID, err := uuid.Parse(networkInfo.GetAdapterId())
		if err != nil {
			return nil, fmt.Errorf("invalid adapter id %q: %w", networkInfo.GetAdapterId(), err)
		}

		adapterKey := random.AlphaNumeric(netdev.KeyLength)
		networkAdapter := repositories.NewVMNetworkAdapter(adapterID, vmID, network.GetID(), adapterKey, networkInfo.GetMacAddress(), networkInfo.GetFixedAddresses(), networkInfo.GetFloatingAddresses(), networkInfo.GetAdapterConfigVersion())
		dbContext.NetworkAdapters().Insert(networkAdapter)

		networkAdapterIDs = append(networkAdapterIDs, networkAdapter.GetID())
	}

	vm := repositories.NewVM(
		vmID,
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetReadonlyDisk(),
		req.GetImage(),
		networkAdapterIDs,
		req.GetCloudInit().GetMeta(),
		req.GetCloudInit().GetVendor(),
		req.GetCloudInit().GetUser(),
		req.GetCloudInit().GetNetwork(),
		types.VMStateStopped,
		req.GetSerialNumber(),
	)

	dbContext.Vms().Insert(vm)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	// TODO: whatever we need
	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.CreateVM(vmID, req.StartImmediately)

	return &proto.CreateVMResponse{}, nil
}

func (s *VMServiceServer) ModifyVM(_ context.Context, _ *proto.ModifyVMRequest) (*proto.ModifyVMResponse, error) {
	panic("implement me")
}

func (s *VMServiceServer) qemuManager() (qemumanager.QemuServiceClient, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(config.C.QemuManagerAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return qemumanager.NewQemuServiceClient(conn), conn, nil
}

func (s *VMServiceServer) networkManager() (networkmanager.NetworkServiceClient, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(config.C.NetworkManagerAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return networkmanager.NewNetworkServiceClient(conn), conn, nil
}

func (s *VMServiceServer) StartVM(ctx context.Context, req *proto.StartVMRequest) (*proto.StartVMResponse, error) {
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

	_, err = qemuManager.StartVM(ctx, &qemumanager.StartVMRequest{
		Id:      req.VmId,
		Volumes: volumes,
	})
	if err != nil {
		return nil, err
	}

	return &proto.StartVMResponse{}, nil
}

func (s *VMServiceServer) StopVM(ctx context.Context, req *proto.StopVMRequest) (*proto.StopVMResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.VmId))

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.StopVM(ctx, &qemumanager.StopVMRequest{
		Id: req.VmId,
	})
	if err != nil {
		return nil, err
	}

	return &proto.StopVMResponse{}, nil
}

func (s *VMServiceServer) RestartVM(ctx context.Context, req *proto.RestartVMRequest) (*proto.RestartVMResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.VmId))

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.RestartVM(ctx, &qemumanager.RestartVMRequest{
		Id: req.VmId,
	})
	if err != nil {
		return nil, err
	}

	return &proto.RestartVMResponse{}, nil
}

func (s *VMServiceServer) DeleteVM(ctx context.Context, req *proto.DeleteVMRequest) (*proto.DeleteVMResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.VmId))

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.DeleteVM(ctx, &qemumanager.DeleteVMRequest{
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

	vmID, err := uuid.Parse(req.VmId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.VmId, err)
	}

	vm, err := dbContext.Vms().Find(ctx, vmID)
	if errors.Is(err, repositories.ErrVMNotFound) {
		logging.FromContext(ctx).Warnf("vm %s has no agent record, delete is satisfied", req.VmId)
		return &proto.DeleteVMResponse{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("getting vm: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithVMID(vm.GetID()))
	if err != nil {
		return nil, fmt.Errorf("getting network adapters: %w", err)
	}

	networkManager, networkManagerConn, err := s.networkManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkIDs := make([]uuid.UUID, 0, len(adapters))

	for _, adapter := range adapters {
		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
		if err != nil {
			return nil, fmt.Errorf("getting network of adapter %s: %w", adapter.GetAdapterKey(), err)
		}

		err = reconciler.RemoveNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_MACVTAP)
		if err != nil {
			return nil, fmt.Errorf("calling network manager to remove adapter: %w", err)
		}

		networkIDs = append(networkIDs, adapter.GetNetworkID())
		dbContext.NetworkAdapters().Delete(adapter)
	}

	dbContext.Vms().Delete(vm)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.RemoveUnusedNetworks(networkIDs)

	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)
	events.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(ioc.GetDependency[clock.Service](interceptors.GetScope(ctx)).Now().UnixMilli()),
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.VmId,
				Kind: &protoTypes.InstanceEvent_DeletedEvent{
					DeletedEvent: &protoTypes.InstanceDeletedEvent{},
				},
			},
		},
	})

	return &proto.DeleteVMResponse{}, nil
}

func (s *VMServiceServer) OpenSerialConsole(ctx context.Context, req *proto.OpenVmSerialConsoleRequest) (*proto.OpenVmSerialConsoleResponse, error) {
	scope := interceptors.GetScope(ctx)

	instanceID, err := uuid.Parse(req.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(instanceID)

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

func (s *VMServiceServer) GetVM(ctx context.Context, req *proto.GetVMRequest) (*proto.GetVMResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vmID, err := uuid.Parse(req.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetVmId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	vm, err := dbContext.Vms().Find(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("getting vm: %w", err)
	}

	placementStatus, err := mapPlacementStatus(vm.GetPlacementStatus())
	if err != nil {
		return nil, err
	}

	state, err := mapVMState(vm.GetState())
	if err != nil {
		return nil, err
	}

	return &proto.GetVMResponse{
		PlacementStatus: placementStatus,
		PlacementError:  vm.GetPlacementError(),
		State:           state,
	}, nil
}

func mapVMState(state types.VMState) (proto.InstanceState, error) {
	switch state {
	case types.VMStateRunning:
		return proto.InstanceState_Running, nil
	case types.VMStateStopped:
		return proto.InstanceState_Stopped, nil
	default:
		return 0, fmt.Errorf("unknown vm state: %s", state)
	}
}

func mapPlacementStatus(status repositories.VMPlacementStatus) (proto.VmPlacementStatus, error) {
	switch status {
	case repositories.VMPlacementStatusPending:
		return proto.VmPlacementStatus_Pending, nil
	case repositories.VMPlacementStatusPlaced:
		return proto.VmPlacementStatus_Placed, nil
	case repositories.VMPlacementStatusFailed:
		return proto.VmPlacementStatus_Failed, nil
	default:
		return 0, fmt.Errorf("unknown placement status: %s", status)
	}
}
