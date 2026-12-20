package management

import (
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/networkmanager"
	"beanstack/api/networkmanager/networkmanagerconnect"
	"beanstack/api/qemumanager"
	"beanstack/api/qemumanager/qemumanagerconnect"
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

	proto "beanstack/api/agent/management"
	protoTypes "beanstack/api/types"

	"codeberg.org/gwenya/go-fanout"
	"connectrpc.com/connect"
	"github.com/The127/go-clock"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type VMServiceServer struct {
	managementconnect.UnimplementedVmServiceHandler

	endpoints services.Endpoints
}

func NewVMServiceServer(endpoints services.Endpoints) *VMServiceServer {
	return &VMServiceServer{endpoints: endpoints}
}

func (s *VMServiceServer) CreateVM(ctx context.Context, req *connect.Request[proto.CreateVMRequest]) (*connect.Response[proto.CreateVMResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vmID, err := uuid.Parse(req.Msg.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetVmId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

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
		networkAdapter := repositories.NewVMNetworkAdapter(adapterID, vmID, network.GetID(), adapterKey, networkInfo.GetMacAddress(), networkInfo.GetFixedAddresses(), networkInfo.GetFloatingAddresses(), networkInfo.GetAdapterConfigVersion())
		dbContext.NetworkAdapters().Insert(networkAdapter)

		networkAdapterIDs = append(networkAdapterIDs, networkAdapter.GetID())
	}

	vm := repositories.NewVM(
		vmID, req.Msg.
			GetMachineSpec().GetCpuCores(), req.Msg.
			GetMachineSpec().GetRamBytes(), req.Msg.
			GetMachineSpec().GetDiskBytes(), req.Msg.
			GetReadonlyDisk(), req.Msg.
			GetImage(), networkAdapterIDs, req.Msg.
			GetCloudInit().GetMeta(), req.Msg.
			GetCloudInit().GetVendor(), req.Msg.
			GetCloudInit().GetUser(), req.Msg.
			GetCloudInit().GetNetwork(), types.VMStateStopped, req.Msg.
			GetSerialNumber(),
	)

	dbContext.Vms().Insert(vm)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	// TODO: whatever we need
	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.CreateVM(ctx, vmID, req.Msg.StartImmediately)

	return connect.NewResponse(&proto.CreateVMResponse{}), nil
}

func (s *VMServiceServer) ModifyVM(_ context.Context, _ *connect.Request[proto.ModifyVMRequest]) (*connect.Response[proto.ModifyVMResponse], error) {
	panic("implement me")
}

func (s *VMServiceServer) qemuManager() (qemumanagerconnect.QemuServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(s.endpoints.QemuManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}

	return qemumanagerconnect.NewQemuServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (s *VMServiceServer) networkManager() (networkmanagerconnect.NetworkServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(s.endpoints.NetworkManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}

	return networkmanagerconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (s *VMServiceServer) StartVM(ctx context.Context, req *connect.Request[proto.StartVMRequest]) (*connect.Response[proto.StartVMResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.Msg.VmId))

	realized, err := realizeVolumes(ctx, s.endpoints.StorageManagerAPI, req.Msg.GetVolumes())
	if err != nil {
		return nil, err
	}

	volumes := make([]*qemumanager.VolumeInfo, 0, len(realized))
	for _, volume := range realized {
		if volume.Content != protoTypes.VolumeContent_VOLUME_CONTENT_BLOCK {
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

	_, err = qemuManager.StartVM(ctx, connect.NewRequest(&qemumanager.StartVMRequest{
		Id:      req.Msg.VmId,
		Volumes: volumes,
	}))
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StartVMResponse{}), nil
}

func (s *VMServiceServer) StopVM(ctx context.Context, req *connect.Request[proto.StopVMRequest]) (*connect.Response[proto.StopVMResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.Msg.VmId))

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.StopVM(ctx, connect.NewRequest(&qemumanager.StopVMRequest{
		Id: req.Msg.VmId,
	}))
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StopVMResponse{}), nil
}

func (s *VMServiceServer) RestartVM(ctx context.Context, req *connect.Request[proto.RestartVMRequest]) (*connect.Response[proto.RestartVMResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.Msg.VmId))

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.RestartVM(ctx, connect.NewRequest(&qemumanager.RestartVMRequest{
		Id: req.Msg.VmId,
	}))
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.RestartVMResponse{}), nil
}

func (s *VMServiceServer) DeleteVM(ctx context.Context, req *connect.Request[proto.DeleteVMRequest]) (*connect.Response[proto.DeleteVMResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", req.Msg.VmId))

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.DeleteVM(ctx, connect.NewRequest(&qemumanager.DeleteVMRequest{
		Id: req.Msg.VmId,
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

	vmID, err := uuid.Parse(req.Msg.VmId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.VmId, err)
	}

	vm, err := dbContext.Vms().Find(ctx, vmID)
	if errors.Is(err, repositories.ErrVMNotFound) {
		logging.FromContext(ctx).Warnf("vm %s has no agent record, delete is satisfied", req.Msg.VmId)
		return connect.NewResponse(&proto.DeleteVMResponse{}), nil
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

		err = reconciler.RemoveNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP)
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
	r.RemoveUnusedNetworks(ctx, networkIDs)

	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)
	events.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(ioc.GetDependency[clock.Service](interceptors.GetScope(ctx)).Now().UnixMilli()),
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.Msg.VmId,
				Kind: &protoTypes.InstanceEvent_DeletedEvent{
					DeletedEvent: &protoTypes.InstanceDeletedEvent{},
				},
			},
		},
	})

	return connect.NewResponse(&proto.DeleteVMResponse{}), nil
}

func (s *VMServiceServer) OpenSerialConsole(ctx context.Context, req *connect.Request[proto.OpenVmSerialConsoleRequest]) (*connect.Response[proto.OpenVmSerialConsoleResponse], error) {
	scope := interceptors.GetScope(ctx)

	instanceID, err := uuid.Parse(req.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(instanceID)

	qemuManager, qemuManagerConn, err := s.qemuManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.StartTerminalServer(ctx, connect.NewRequest(&qemumanager.StartTerminalServerRequest{
		VmId: req.Msg.GetInstanceId(),
	}))
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	select {
	case terminalResponse := <-waitChannel:
		return connect.NewResponse(&proto.OpenVmSerialConsoleResponse{
			Port: int32(terminalResponse.Port), //nolint:gosec // TCP ports from a bound listener are at most 65535.
		}), nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-time.After(time.Second * 5):
		return nil, fmt.Errorf("starting terminal server timed out")
	}
}

func (s *VMServiceServer) GetVM(ctx context.Context, req *connect.Request[proto.GetVMRequest]) (*connect.Response[proto.GetVMResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vmID, err := uuid.Parse(req.Msg.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetVmId(), err)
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

	return connect.NewResponse(&proto.GetVMResponse{
		PlacementStatus: placementStatus,
		PlacementError:  vm.GetPlacementError(),
		State:           state,
	}), nil
}

func mapVMState(state types.VMState) (proto.InstanceState, error) {
	switch state {
	case types.VMStateRunning:
		return proto.InstanceState_INSTANCE_STATE_RUNNING, nil
	case types.VMStateStopped:
		return proto.InstanceState_INSTANCE_STATE_STOPPED, nil
	default:
		return 0, fmt.Errorf("unknown vm state: %s", state)
	}
}

func mapPlacementStatus(status repositories.VMPlacementStatus) (proto.VmPlacementStatus, error) {
	switch status {
	case repositories.VMPlacementStatusPending:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PENDING, nil
	case repositories.VMPlacementStatusPlaced:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PLACED, nil
	case repositories.VMPlacementStatusFailed:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_FAILED, nil
	default:
		return 0, fmt.Errorf("unknown placement status: %s", status)
	}
}
