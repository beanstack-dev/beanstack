package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/containermanager"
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

	"github.com/The127/go-clock"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type ContainerServiceServer struct {
	proto.UnimplementedContainerServiceServer
}

func NewContainerServiceServer() *ContainerServiceServer {
	return &ContainerServiceServer{}
}

func (s *ContainerServiceServer) CreateContainer(ctx context.Context, req *proto.CreateContainerRequest) (*proto.CreateContainerResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	containerID, err := uuid.Parse(req.GetContainerId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetContainerId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", containerID))

	var process *repositories.ContainerProcess

	if req.GetProcess() != nil {
		var terminal *bool
		if req.GetProcess().GetTerminal() != nil {
			terminal = &req.GetProcess().GetTerminal().Value
		}

		var noNewPrivileges *bool
		if req.GetProcess().GetNoNewPrivileges() != nil {
			noNewPrivileges = &req.GetProcess().GetNoNewPrivileges().Value
		}

		process = repositories.NewContainerProcess(
			req.GetProcess().GetArgs(),
			req.GetProcess().GetCwd(),
			req.GetProcess().GetEnv(),
			terminal,
			noNewPrivileges,
		)
	}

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
		networkAdapter := repositories.NewContainerNetworkAdapter(adapterID, containerID, network.GetID(), adapterKey, networkInfo.GetMacAddress(), networkInfo.GetFixedAddresses(), networkInfo.GetFloatingAddresses(), networkInfo.GetAdapterConfigVersion())
		dbContext.NetworkAdapters().Insert(networkAdapter)

		networkAdapterIDs = append(networkAdapterIDs, networkAdapter.GetID())
	}

	container := repositories.NewContainer(
		containerID,
		req.GetContainerSpec().GetCpuQuotaUs(),
		req.GetContainerSpec().GetCpuPeriodUs(),
		req.GetContainerSpec().GetMemoryLimitBytes(),
		req.GetReadonlyRootfs(),
		req.GetImage(),
		req.GetImageMetadata(),
		networkAdapterIDs,
		req.GetHostname(),
		process,
		types.ContainerStateStopped,
		req.GetSerialNumber(),
	)

	dbContext.Containers().Insert(container)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.CreateContainer(containerID, req.GetStartImmediately())

	return &proto.CreateContainerResponse{}, nil
}

func (s *ContainerServiceServer) ModifyContainer(_ context.Context, _ *proto.ModifyContainerRequest) (*proto.ModifyContainerResponse, error) {
	panic("implement me")
}

func (s *ContainerServiceServer) containerManager() (containermanager.ContainerServiceClient, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(config.C.ContainerManagerAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return containermanager.NewContainerServiceClient(conn), conn, nil
}

func (s *ContainerServiceServer) networkManager() (networkmanager.NetworkServiceClient, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(config.C.NetworkManagerAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return networkmanager.NewNetworkServiceClient(conn), conn, nil
}

func (s *ContainerServiceServer) StartContainer(ctx context.Context, req *proto.StartContainerRequest) (*proto.StartContainerResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", req.ContainerId))

	realized, err := realizeVolumes(ctx, req.GetVolumes())
	if err != nil {
		return nil, err
	}

	mounts := make([]*containermanager.VolumeMount, 0, len(realized))
	for _, volume := range realized {
		if volume.Content != protoTypes.VolumeContent_VolumeContentFilesystem {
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

	_, err = containerManager.StartContainer(ctx, &containermanager.StartContainerRequest{
		Id:     req.ContainerId,
		Mounts: mounts,
	})
	if err != nil {
		return nil, err
	}

	return &proto.StartContainerResponse{}, nil
}

func (s *ContainerServiceServer) StopContainer(ctx context.Context, req *proto.StopContainerRequest) (*proto.StopContainerResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", req.ContainerId))

	containerManager, containerManagerConn, err := s.containerManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	_, err = containerManager.StopContainer(ctx, &containermanager.StopContainerRequest{
		Id: req.ContainerId,
	})
	if err != nil {
		return nil, err
	}

	return &proto.StopContainerResponse{}, nil
}

func (s *ContainerServiceServer) RestartContainer(ctx context.Context, req *proto.RestartContainerRequest) (*proto.RestartContainerResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", req.ContainerId))

	containerManager, containerManagerConn, err := s.containerManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	_, err = containerManager.RestartContainer(ctx, &containermanager.RestartContainerRequest{
		Id: req.ContainerId,
	})
	if err != nil {
		return nil, err
	}

	return &proto.RestartContainerResponse{}, nil
}

func (s *ContainerServiceServer) DeleteContainer(ctx context.Context, req *proto.DeleteContainerRequest) (*proto.DeleteContainerResponse, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", req.ContainerId))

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

	_, err = networkManager.DetachInstanceAdapters(ctx, &networkmanager.DetachInstanceAdaptersRequest{
		InstanceId: req.ContainerId,
	})
	if err != nil {
		return nil, fmt.Errorf("calling network manager to detach instance adapters: %w", err)
	}

	_, err = containerManager.DeleteContainer(ctx, &containermanager.DeleteContainerRequest{
		Id: req.ContainerId,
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

	containerID, err := uuid.Parse(req.ContainerId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.ContainerId, err)
	}

	container, err := dbContext.Containers().Find(ctx, containerID)
	if errors.Is(err, repositories.ErrContainerNotFound) {
		logging.FromContext(ctx).Warnf("container %s has no agent record, delete is satisfied", req.ContainerId)
		return &proto.DeleteContainerResponse{}, nil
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

		err = reconciler.RemoveNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_MACVLAN)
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
	r.RemoveUnusedNetworks(networkIDs)

	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)
	events.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(ioc.GetDependency[clock.Service](interceptors.GetScope(ctx)).Now().UnixMilli()),
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.ContainerId,
				Kind: &protoTypes.InstanceEvent_DeletedEvent{
					DeletedEvent: &protoTypes.InstanceDeletedEvent{},
				},
			},
		},
	})

	return &proto.DeleteContainerResponse{}, nil
}

func (s *ContainerServiceServer) OpenSerialConsole(ctx context.Context, req *proto.OpenContainerConsoleRequest) (*proto.OpenContainerConsoleResponse, error) {
	scope := interceptors.GetScope(ctx)

	instanceID, err := uuid.Parse(req.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(instanceID)

	containerManager, containerManagerConn, err := s.containerManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	_, err = containerManager.StartTerminalServer(ctx, &containermanager.StartTerminalServerRequest{
		ContainerId: req.GetInstanceId(),
	})
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	select {
	case terminalResponse := <-waitChannel:
		return &proto.OpenContainerConsoleResponse{
			Port: int32(terminalResponse.Port), //nolint:gosec // TCP ports from a bound listener are at most 65535.
		}, nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-time.After(time.Second * 5):
		return nil, fmt.Errorf("starting terminal server timed out")
	}
}

func (s *ContainerServiceServer) GetContainer(ctx context.Context, req *proto.GetContainerRequest) (*proto.GetContainerResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	containerID, err := uuid.Parse(req.GetContainerId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetContainerId(), err)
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

	return &proto.GetContainerResponse{
		PlacementStatus: placementStatus,
		PlacementError:  container.GetPlacementError(),
		State:           state,
	}, nil
}

func mapContainerState(state types.ContainerState) (proto.InstanceState, error) {
	switch state {
	case types.ContainerStateRunning:
		return proto.InstanceState_Running, nil
	case types.ContainerStateStopped:
		return proto.InstanceState_Stopped, nil
	default:
		return 0, fmt.Errorf("unknown container state: %s", state)
	}
}

func mapContainerPlacementStatus(status repositories.ContainerPlacementStatus) (proto.VmPlacementStatus, error) {
	switch status {
	case repositories.ContainerPlacementStatusPending:
		return proto.VmPlacementStatus_Pending, nil
	case repositories.ContainerPlacementStatusPlaced:
		return proto.VmPlacementStatus_Placed, nil
	case repositories.ContainerPlacementStatusFailed:
		return proto.VmPlacementStatus_Failed, nil
	default:
		return 0, fmt.Errorf("unknown placement status: %s", status)
	}
}
