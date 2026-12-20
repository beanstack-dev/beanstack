package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/containermanager"
	"beanstack/api/containermanager/containermanagerconnect"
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

type ContainerServiceServer struct {
	managementconnect.UnimplementedContainerServiceHandler

	endpoints services.Endpoints
}

func NewContainerServiceServer(endpoints services.Endpoints) *ContainerServiceServer {
	return &ContainerServiceServer{endpoints: endpoints}
}

func (s *ContainerServiceServer) CreateContainer(ctx context.Context, req *connect.Request[proto.CreateContainerRequest]) (*connect.Response[proto.CreateContainerResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	containerID, err := uuid.Parse(req.Msg.GetContainerId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetContainerId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", containerID))

	var process *repositories.ContainerProcess

	if req.Msg.GetProcess() != nil {
		var terminal *bool
		if req.Msg.GetProcess().GetTerminal() != nil {
			terminal = &req.Msg.GetProcess().GetTerminal().Value
		}

		var noNewPrivileges *bool
		if req.Msg.GetProcess().GetNoNewPrivileges() != nil {
			noNewPrivileges = &req.Msg.GetProcess().GetNoNewPrivileges().Value
		}

		process = repositories.NewContainerProcess(req.Msg.
			GetProcess().GetArgs(), req.Msg.
			GetProcess().GetCwd(), req.Msg.
			GetProcess().GetEnv(), terminal,
			noNewPrivileges,
		)
	}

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
		networkAdapter := repositories.NewContainerNetworkAdapter(adapterID, containerID, network.GetID(), adapterKey, networkInfo.GetMacAddress(), networkInfo.GetFixedAddresses(), networkInfo.GetFloatingAddresses(), networkInfo.GetAdapterConfigVersion())
		dbContext.NetworkAdapters().Insert(networkAdapter)

		networkAdapterIDs = append(networkAdapterIDs, networkAdapter.GetID())
	}

	container := repositories.NewContainer(
		containerID, req.Msg.
			GetContainerSpec().GetCpuQuotaUs(), req.Msg.
			GetContainerSpec().GetCpuPeriodUs(), req.Msg.
			GetContainerSpec().GetMemoryLimitBytes(), req.Msg.
			GetReadonlyRootfs(), req.Msg.
			GetImage(), req.Msg.
			GetImageMetadata(), networkAdapterIDs, req.Msg.
			GetHostname(), process,
		types.ContainerStateStopped, req.Msg.
			GetSerialNumber(),
	)

	dbContext.Containers().Insert(container)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.CreateContainer(ctx, containerID, req.Msg.GetStartImmediately())

	return connect.NewResponse(&proto.CreateContainerResponse{}), nil
}

func (s *ContainerServiceServer) ModifyContainer(_ context.Context, _ *connect.Request[proto.ModifyContainerRequest]) (*connect.Response[proto.ModifyContainerResponse], error) {
	panic("implement me")
}

func (s *ContainerServiceServer) containerManager() (containermanagerconnect.ContainerServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(s.endpoints.ContainerManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}

	return containermanagerconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (s *ContainerServiceServer) networkManager() (networkmanagerconnect.NetworkServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(s.endpoints.NetworkManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}

	return networkmanagerconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (s *ContainerServiceServer) StartContainer(ctx context.Context, req *connect.Request[proto.StartContainerRequest]) (*connect.Response[proto.StartContainerResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", req.Msg.ContainerId))

	realized, err := realizeVolumes(ctx, s.endpoints.StorageManagerAPI, req.Msg.GetVolumes())
	if err != nil {
		return nil, err
	}

	mounts := make([]*containermanager.VolumeMount, 0, len(realized))
	for _, volume := range realized {
		if volume.Content != protoTypes.VolumeContent_VOLUME_CONTENT_FILESYSTEM {
			return nil, fmt.Errorf("a container can only consume filesystem volumes, got %s", volume.Content)
		}

		if volume.Destination == "" {
			return nil, fmt.Errorf("a volume mount needs a destination")
		}

		mounts = append(mounts, &containermanager.VolumeMount{
			SourcePath:  volume.Path,
			Destination: volume.Destination,
		})
	}

	containerManager, containerManagerConn, err := s.containerManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	_, err = containerManager.StartContainer(ctx, connect.NewRequest(&containermanager.StartContainerRequest{
		Id:     req.Msg.ContainerId,
		Mounts: mounts,
	}))
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StartContainerResponse{}), nil
}

func (s *ContainerServiceServer) StopContainer(ctx context.Context, req *connect.Request[proto.StopContainerRequest]) (*connect.Response[proto.StopContainerResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", req.Msg.ContainerId))

	containerManager, containerManagerConn, err := s.containerManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	_, err = containerManager.StopContainer(ctx, connect.NewRequest(&containermanager.StopContainerRequest{
		Id: req.Msg.ContainerId,
	}))
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StopContainerResponse{}), nil
}

func (s *ContainerServiceServer) RestartContainer(ctx context.Context, req *connect.Request[proto.RestartContainerRequest]) (*connect.Response[proto.RestartContainerResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", req.Msg.ContainerId))

	containerManager, containerManagerConn, err := s.containerManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	_, err = containerManager.RestartContainer(ctx, connect.NewRequest(&containermanager.RestartContainerRequest{
		Id: req.Msg.ContainerId,
	}))
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.RestartContainerResponse{}), nil
}

func (s *ContainerServiceServer) DeleteContainer(ctx context.Context, req *connect.Request[proto.DeleteContainerRequest]) (*connect.Response[proto.DeleteContainerResponse], error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", req.Msg.ContainerId))

	containerManager, containerManagerConn, err := s.containerManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	networkManager, networkManagerConn, err := s.networkManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	_, err = networkManager.DetachInstanceAdapters(ctx, connect.NewRequest(&networkmanager.DetachInstanceAdaptersRequest{
		InstanceId: req.Msg.ContainerId,
	}))
	if err != nil {
		return nil, fmt.Errorf("calling network manager to detach instance adapters: %w", err)
	}

	_, err = containerManager.DeleteContainer(ctx, connect.NewRequest(&containermanager.DeleteContainerRequest{
		Id: req.Msg.ContainerId,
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

	containerID, err := uuid.Parse(req.Msg.ContainerId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.ContainerId, err)
	}

	container, err := dbContext.Containers().Find(ctx, containerID)
	if errors.Is(err, repositories.ErrContainerNotFound) {
		logging.FromContext(ctx).Warnf("container %s has no agent record, delete is satisfied", req.Msg.ContainerId)
		return connect.NewResponse(&proto.DeleteContainerResponse{}), nil
	}

	if err != nil {
		return nil, fmt.Errorf("getting container: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithContainerID(container.GetID()))
	if err != nil {
		return nil, fmt.Errorf("getting network adapters: %w", err)
	}

	networkIDs := make([]uuid.UUID, 0, len(adapters))

	for _, adapter := range adapters {
		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
		if err != nil {
			return nil, fmt.Errorf("getting network of adapter %s: %w", adapter.GetAdapterKey(), err)
		}

		err = reconciler.RemoveNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN)
		if err != nil {
			return nil, fmt.Errorf("calling network manager to remove adapter: %w", err)
		}

		networkIDs = append(networkIDs, adapter.GetNetworkID())
		dbContext.NetworkAdapters().Delete(adapter)
	}

	dbContext.Containers().Delete(container)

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
				InstanceId: req.Msg.ContainerId,
				Kind: &protoTypes.InstanceEvent_DeletedEvent{
					DeletedEvent: &protoTypes.InstanceDeletedEvent{},
				},
			},
		},
	})

	return connect.NewResponse(&proto.DeleteContainerResponse{}), nil
}

func (s *ContainerServiceServer) OpenSerialConsole(ctx context.Context, req *connect.Request[proto.OpenContainerConsoleRequest]) (*connect.Response[proto.OpenContainerConsoleResponse], error) {
	scope := interceptors.GetScope(ctx)

	instanceID, err := uuid.Parse(req.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(instanceID)

	containerManager, containerManagerConn, err := s.containerManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	_, err = containerManager.StartTerminalServer(ctx, connect.NewRequest(&containermanager.StartTerminalServerRequest{
		ContainerId: req.Msg.GetInstanceId(),
	}))
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	select {
	case terminalResponse := <-waitChannel:
		return connect.NewResponse(&proto.OpenContainerConsoleResponse{
			Port: int32(terminalResponse.Port), //nolint:gosec // TCP ports from a bound listener are at most 65535.
		}), nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-time.After(time.Second * 5):
		return nil, fmt.Errorf("starting terminal server timed out")
	}
}

func (s *ContainerServiceServer) GetContainer(ctx context.Context, req *connect.Request[proto.GetContainerRequest]) (*connect.Response[proto.GetContainerResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	containerID, err := uuid.Parse(req.Msg.GetContainerId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetContainerId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", containerID))

	container, err := dbContext.Containers().Find(ctx, containerID)
	if err != nil {
		return nil, fmt.Errorf("getting container: %w", err)
	}

	placementStatus, err := mapContainerPlacementStatus(container.GetPlacementStatus())
	if err != nil {
		return nil, err
	}

	state, err := mapContainerState(container.GetState())
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.GetContainerResponse{
		PlacementStatus: placementStatus,
		PlacementError:  container.GetPlacementError(),
		State:           state,
	}), nil
}

func mapContainerState(state types.ContainerState) (proto.InstanceState, error) {
	switch state {
	case types.ContainerStateRunning:
		return proto.InstanceState_INSTANCE_STATE_RUNNING, nil
	case types.ContainerStateStopped:
		return proto.InstanceState_INSTANCE_STATE_STOPPED, nil
	default:
		return 0, fmt.Errorf("unknown container state: %s", state)
	}
}

func mapContainerPlacementStatus(status repositories.ContainerPlacementStatus) (proto.VmPlacementStatus, error) {
	switch status {
	case repositories.ContainerPlacementStatusPending:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PENDING, nil
	case repositories.ContainerPlacementStatusPlaced:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PLACED, nil
	case repositories.ContainerPlacementStatusFailed:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_FAILED, nil
	default:
		return 0, fmt.Errorf("unknown placement status: %s", status)
	}
}
