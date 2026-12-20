package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/microvmmanager"
	"beanstack/api/microvmmanager/microvmmanagerconnect"
	"beanstack/api/networkmanager"
	"beanstack/api/networkmanager/networkmanagerconnect"
	protoTypes "beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/random"
	"context"
	"errors"
	"fmt"
	"time"

	"codeberg.org/gwenya/go-fanout"
	"connectrpc.com/connect"
	"github.com/The127/go-clock"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type MicroVMServiceServer struct {
	managementconnect.UnimplementedMicroVmServiceHandler

	endpoints services.Endpoints
}

func NewMicroVMServiceServer(endpoints services.Endpoints) *MicroVMServiceServer {
	return &MicroVMServiceServer{endpoints: endpoints}
}

func (s *MicroVMServiceServer) CreateMicroVM(ctx context.Context, req *connect.Request[proto.CreateMicroVMRequest]) (*connect.Response[proto.CreateMicroVMResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microVMID, err := uuid.Parse(req.Msg.GetMicroVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetMicroVmId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", microVMID))

	networkAdapterIDs := make([]uuid.UUID, 0, len(req.Msg.GetNetworks()))

	for _, networkInfo := range req.Msg.GetNetworks() {
		network, err := resolveNetwork(ctx, dbContext, networkInfo)
		if err != nil {
			return nil, fmt.Errorf("resolving network: %w", err)
		}

		adapterID, err := uuid.Parse(networkInfo.GetAdapterId())
		if err != nil {
			return nil, fmt.Errorf("invalid adapter id %q: %w", networkInfo.GetAdapterId(), err)
		}

		adapterKey := random.AlphaNumeric(netdev.KeyLength)
		networkAdapter := repositories.NewMicroVMNetworkAdapter(adapterID, microVMID, network.GetID(), adapterKey, networkInfo.GetMacAddress(), networkInfo.GetFixedAddresses(), networkInfo.GetFloatingAddresses(), networkInfo.GetAdapterConfigVersion())
		dbContext.NetworkAdapters().Insert(networkAdapter)

		networkAdapterIDs = append(networkAdapterIDs, networkAdapter.GetID())
	}

	initMode, err := initModeOf(req.Msg.GetInitMode())
	if err != nil {
		return nil, err
	}

	microVM := repositories.NewMicroVM(
		microVMID, req.Msg.
			GetMachineSpec().GetCpuCores(), req.Msg.
			GetMachineSpec().GetRamBytes(), req.Msg.
			GetMachineSpec().GetDiskBytes(), req.Msg.
			GetReadonlyDisk(), req.Msg.
			GetImage(), networkAdapterIDs, req.Msg.
			GetKernel(), initMode, req.Msg.
			GetCloudInit().GetMeta(), req.Msg.
			GetCloudInit().GetVendor(), req.Msg.
			GetCloudInit().GetUser(), req.Msg.
			GetCloudInit().GetNetwork(), req.Msg.
			GetImageMetadata(), types.MicroVMStateStopped, req.Msg.
			GetSerialNumber(),
	)

	dbContext.MicroVms().Insert(microVM)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.CreateMicroVM(ctx, microVMID, req.Msg.GetStartImmediately())

	return connect.NewResponse(&proto.CreateMicroVMResponse{}), nil
}

func initModeOf(mode protoTypes.InitMode) (repositories.InitMode, error) {
	switch mode {
	case protoTypes.InitMode_INIT_MODE_IMAGE:
		return repositories.InitModeImage, nil

	case protoTypes.InitMode_INIT_MODE_BEANSTACK:
		return repositories.InitModeBeanstack, nil

	default:
		return "", fmt.Errorf("unknown init mode: %s", mode)
	}
}

func (s *MicroVMServiceServer) ModifyMicroVM(_ context.Context, _ *connect.Request[proto.ModifyMicroVMRequest]) (*connect.Response[proto.ModifyMicroVMResponse], error) {
	panic("implement me")
}

func (s *MicroVMServiceServer) microVMManager() (microvmmanagerconnect.MicroVmServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(s.endpoints.MicroVMManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}

	return microvmmanagerconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (s *MicroVMServiceServer) networkManager() (networkmanagerconnect.NetworkServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(s.endpoints.NetworkManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}

	return networkmanagerconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (s *MicroVMServiceServer) StartMicroVM(ctx context.Context, req *connect.Request[proto.StartMicroVMRequest]) (*connect.Response[proto.StartMicroVMResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", req.Msg.MicroVmId))

	realized, err := realizeVolumes(ctx, s.endpoints.StorageManagerAPI, req.Msg.GetVolumes())
	if err != nil {
		return nil, err
	}

	volumes := make([]*microvmmanager.VolumeInfo, 0, len(realized))
	for _, volume := range realized {
		if volume.Content != protoTypes.VolumeContent_VOLUME_CONTENT_BLOCK {
			return nil, fmt.Errorf("a microvm can only consume block volumes, got %s", volume.Content)
		}

		volumes = append(volumes, &microvmmanager.VolumeInfo{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
	}

	microVMManager, microVMManagerConn, err := s.microVMManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	_, err = microVMManager.StartVM(ctx, connect.NewRequest(&microvmmanager.StartVMRequest{
		Id:      req.Msg.MicroVmId,
		Volumes: volumes,
	}))
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StartMicroVMResponse{}), nil
}

func (s *MicroVMServiceServer) StopMicroVM(ctx context.Context, req *connect.Request[proto.StopMicroVMRequest]) (*connect.Response[proto.StopMicroVMResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", req.Msg.MicroVmId))

	microVMManager, microVMManagerConn, err := s.microVMManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	_, err = microVMManager.StopVM(ctx, connect.NewRequest(&microvmmanager.StopVMRequest{
		Id: req.Msg.MicroVmId,
	}))
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StopMicroVMResponse{}), nil
}

func (s *MicroVMServiceServer) RestartMicroVM(ctx context.Context, req *connect.Request[proto.RestartMicroVMRequest]) (*connect.Response[proto.RestartMicroVMResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", req.Msg.MicroVmId))

	microVMManager, microVMManagerConn, err := s.microVMManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	_, err = microVMManager.RestartVM(ctx, connect.NewRequest(&microvmmanager.RestartVMRequest{
		Id: req.Msg.MicroVmId,
	}))
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.RestartMicroVMResponse{}), nil
}

func (s *MicroVMServiceServer) DeleteMicroVM(ctx context.Context, req *connect.Request[proto.DeleteMicroVMRequest]) (*connect.Response[proto.DeleteMicroVMResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", req.Msg.MicroVmId))

	microVMManager, microVMManagerConn, err := s.microVMManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	_, err = microVMManager.DeleteVM(ctx, connect.NewRequest(&microvmmanager.DeleteVMRequest{
		Id: req.Msg.MicroVmId,
	}))
	if err != nil {
		return nil, err
	}

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microvmID, err := uuid.Parse(req.Msg.MicroVmId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.MicroVmId, err)
	}

	microVM, err := dbContext.MicroVms().Find(ctx, microvmID)
	if errors.Is(err, repositories.ErrMicroVMNotFound) {
		logging.FromContext(ctx).Warnf("microvm %s has no agent record, delete is satisfied", req.Msg.MicroVmId)
		return connect.NewResponse(&proto.DeleteMicroVMResponse{}), nil
	}

	if err != nil {
		return nil, fmt.Errorf("getting microvm: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithMicroVMID(microVM.GetID()))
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

		err = reconciler.RemoveNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP)
		if err != nil {
			return nil, fmt.Errorf("calling network manager to remove adapter: %w", err)
		}

		networkIDs = append(networkIDs, adapter.GetNetworkID())
		dbContext.NetworkAdapters().Delete(adapter)
	}

	dbContext.MicroVms().Delete(microVM)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.RemoveUnusedNetworks(ctx, networkIDs)

	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)
	events.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(ioc.GetDependency[clock.Service](interceptors.GetScope(ctx)).Now().UnixMilli()),
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.Msg.MicroVmId,
				Kind: &protoTypes.InstanceEvent_DeletedEvent{
					DeletedEvent: &protoTypes.InstanceDeletedEvent{},
				},
			},
		},
	})

	return connect.NewResponse(&proto.DeleteMicroVMResponse{}), nil
}

func (s *MicroVMServiceServer) OpenSerialConsole(ctx context.Context, req *connect.Request[proto.OpenMicrovmSerialConsoleRequest]) (*connect.Response[proto.OpenMicrovmSerialConsoleResponse], error) {
	scope := interceptors.GetScope(ctx)

	instanceID, err := uuid.Parse(req.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(instanceID)

	microVMManager, microVMManagerConn, err := s.microVMManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	_, err = microVMManager.StartTerminalServer(ctx, connect.NewRequest(&microvmmanager.StartTerminalServerRequest{
		VmId: req.Msg.GetInstanceId(),
	}))
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	select {
	case terminalResponse := <-waitChannel:
		return connect.NewResponse(&proto.OpenMicrovmSerialConsoleResponse{
			Port: int32(terminalResponse.Port), //nolint:gosec // TCP ports from a bound listener are at most 65535.
		}), nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-time.After(time.Second * 5):
		return nil, fmt.Errorf("starting terminal server timed out")
	}
}

func (s *MicroVMServiceServer) GetMicroVM(ctx context.Context, req *connect.Request[proto.GetMicroVMRequest]) (*connect.Response[proto.GetMicroVMResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microVMID, err := uuid.Parse(req.Msg.GetMicroVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetMicroVmId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", microVMID))

	microVM, err := dbContext.MicroVms().Find(ctx, microVMID)
	if err != nil {
		return nil, fmt.Errorf("getting microvm: %w", err)
	}

	placementStatus, err := mapMicroVMPlacementStatus(microVM.GetPlacementStatus())
	if err != nil {
		return nil, err
	}

	state, err := mapMicroVMState(microVM.GetState())
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.GetMicroVMResponse{
		PlacementStatus: placementStatus,
		PlacementError:  microVM.GetPlacementError(),
		State:           state,
	}), nil
}

func mapMicroVMState(state types.MicroVMState) (proto.InstanceState, error) {
	switch state {
	case types.MicroVMStateRunning:
		return proto.InstanceState_INSTANCE_STATE_RUNNING, nil
	case types.MicroVMStateStopped:
		return proto.InstanceState_INSTANCE_STATE_STOPPED, nil
	default:
		return 0, fmt.Errorf("unknown microvm state: %s", state)
	}
}

func mapMicroVMPlacementStatus(status repositories.MicroVMPlacementStatus) (proto.VmPlacementStatus, error) {
	switch status {
	case repositories.MicroVMPlacementStatusPending:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PENDING, nil
	case repositories.MicroVMPlacementStatusPlaced:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PLACED, nil
	case repositories.MicroVMPlacementStatusFailed:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_FAILED, nil
	default:
		return 0, fmt.Errorf("unknown placement status: %s", status)
	}
}
