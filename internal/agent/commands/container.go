package commands

import (
	"beanstack/api/containermanager"
	"beanstack/api/networkmanager"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/models"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	sharedTypes "beanstack/internal/shared/types"
	"beanstack/internal/utils/random"
	"context"
	"errors"
	"fmt"

	"codeberg.org/gwenya/go-fanout"
	"connectrpc.com/connect"
	"github.com/The127/go-clock"
	"github.com/google/uuid"
)

type CreateContainerCommand struct {
	ID               uuid.UUID
	Image            string
	ImageMetadata    string
	CPUQuotaUs       uint32
	CPUPeriodUs      uint32
	MemoryLimitBytes uint64
	ReadonlyRootfs   bool
	Hostname         string
	Process          *models.ContainerProcess
	Networks         []NetworkInfo
	StartImmediately bool
	SerialNumber     string
}

type CreateContainerResult struct{}

type CreateContainerHandler struct {
	dbFactory  db.Factory
	reconciler reconciler.Reconciler
}

func NewCreateContainerHandler(dbFactory db.Factory, reconciler reconciler.Reconciler) *CreateContainerHandler {
	return &CreateContainerHandler{
		dbFactory:  dbFactory,
		reconciler: reconciler,
	}
}

func (h *CreateContainerHandler) Handle(ctx context.Context, command CreateContainerCommand) (CreateContainerResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return CreateContainerResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", command.ID))

	networkAdapters := make([]*models.NetworkAdapter, 0, len(command.Networks))
	networkAdapterIDs := make([]uuid.UUID, 0, len(command.Networks))

	for _, networkInfo := range command.Networks {
		network, err := resolveNetwork(ctx, dbContext, networkInfo)
		if err != nil {
			return CreateContainerResult{}, fmt.Errorf("resolving network: %w", err)
		}

		adapterKey := random.AlphaNumeric(netdev.KeyLength)
		networkAdapter := models.NewContainerNetworkAdapter(networkInfo.AdapterID, command.ID, network.GetID(), adapterKey, networkInfo.MACAddress, networkInfo.FixedAddresses, networkInfo.FloatingAddresses, networkInfo.AdapterConfigVersion)
		networkAdapters = append(networkAdapters, networkAdapter)
		networkAdapterIDs = append(networkAdapterIDs, networkAdapter.GetID())
	}

	container := models.NewContainer(
		command.ID,
		command.CPUQuotaUs,
		command.CPUPeriodUs,
		command.MemoryLimitBytes,
		command.ReadonlyRootfs,
		command.Image,
		command.ImageMetadata,
		networkAdapterIDs,
		command.Hostname,
		command.Process,
		sharedTypes.ContainerStateStopped,
		command.SerialNumber,
	)

	dbContext.Containers().Insert(container)

	for _, networkAdapter := range networkAdapters {
		dbContext.NetworkAdapters().Insert(networkAdapter)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return CreateContainerResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.reconciler.CreateContainer(ctx, command.ID, command.StartImmediately)

	return CreateContainerResult{}, nil
}

type StartContainerCommand struct {
	ID      string
	Volumes []*types.VmVolumeInfo
}

type StartContainerResult struct{}

type StartContainerHandler struct {
	endpoints services.Endpoints
}

func NewStartContainerHandler(endpoints services.Endpoints) *StartContainerHandler {
	return &StartContainerHandler{
		endpoints: endpoints,
	}
}

func (h *StartContainerHandler) Handle(ctx context.Context, command StartContainerCommand) (StartContainerResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", command.ID))

	realized, err := realizeVolumes(ctx, h.endpoints, command.Volumes)
	if err != nil {
		return StartContainerResult{}, err
	}

	mounts := make([]*containermanager.VolumeMount, 0, len(realized))
	for _, volume := range realized {
		if volume.Content != types.VolumeContent_VOLUME_CONTENT_FILESYSTEM {
			return StartContainerResult{}, fmt.Errorf("a container can only consume filesystem volumes, got %s", volume.Content)
		}

		if volume.Destination == "" {
			return StartContainerResult{}, fmt.Errorf("a volume mount needs a destination")
		}

		mounts = append(mounts, &containermanager.VolumeMount{
			SourcePath:  volume.Path,
			Destination: volume.Destination,
		})
	}

	containerManager, containerManagerConn, err := h.endpoints.ContainerManager()
	if err != nil {
		return StartContainerResult{}, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	_, err = containerManager.StartContainer(ctx, connect.NewRequest(&containermanager.StartContainerRequest{
		Id:     command.ID,
		Mounts: mounts,
	}))
	if err != nil {
		return StartContainerResult{}, managerError("containerManager.StartContainer", err)
	}

	return StartContainerResult{}, nil
}

type StopContainerCommand struct {
	ID string
}

type StopContainerResult struct{}

type StopContainerHandler struct {
	endpoints services.Endpoints
}

func NewStopContainerHandler(endpoints services.Endpoints) *StopContainerHandler {
	return &StopContainerHandler{
		endpoints: endpoints,
	}
}

func (h *StopContainerHandler) Handle(ctx context.Context, command StopContainerCommand) (StopContainerResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", command.ID))

	containerManager, containerManagerConn, err := h.endpoints.ContainerManager()
	if err != nil {
		return StopContainerResult{}, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	_, err = containerManager.StopContainer(ctx, connect.NewRequest(&containermanager.StopContainerRequest{
		Id: command.ID,
	}))
	if err != nil {
		return StopContainerResult{}, managerError("containerManager.StopContainer", err)
	}

	return StopContainerResult{}, nil
}

type RestartContainerCommand struct {
	ID string
}

type RestartContainerResult struct{}

type RestartContainerHandler struct {
	endpoints services.Endpoints
}

func NewRestartContainerHandler(endpoints services.Endpoints) *RestartContainerHandler {
	return &RestartContainerHandler{
		endpoints: endpoints,
	}
}

func (h *RestartContainerHandler) Handle(ctx context.Context, command RestartContainerCommand) (RestartContainerResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", command.ID))

	containerManager, containerManagerConn, err := h.endpoints.ContainerManager()
	if err != nil {
		return RestartContainerResult{}, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	_, err = containerManager.RestartContainer(ctx, connect.NewRequest(&containermanager.RestartContainerRequest{
		Id: command.ID,
	}))
	if err != nil {
		return RestartContainerResult{}, managerError("containerManager.RestartContainer", err)
	}

	return RestartContainerResult{}, nil
}

type DeleteContainerCommand struct {
	ID string
}

type DeleteContainerResult struct{}

type DeleteContainerHandler struct {
	dbFactory   db.Factory
	reconciler  reconciler.Reconciler
	eventFanout fanout.Fanout[*types.Event]
	clock       clock.Service
	endpoints   services.Endpoints
}

func NewDeleteContainerHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, eventFanout fanout.Fanout[*types.Event], clk clock.Service, endpoints services.Endpoints) *DeleteContainerHandler {
	return &DeleteContainerHandler{
		dbFactory:   dbFactory,
		reconciler:  reconciler,
		eventFanout: eventFanout,
		clock:       clk,
		endpoints:   endpoints,
	}
}

func (h *DeleteContainerHandler) Handle(ctx context.Context, command DeleteContainerCommand) (DeleteContainerResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", command.ID))

	containerManager, containerManagerConn, err := h.endpoints.ContainerManager()
	if err != nil {
		return DeleteContainerResult{}, err
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	networkManager, networkManagerConn, err := h.endpoints.NetworkManager()
	if err != nil {
		return DeleteContainerResult{}, err
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	_, err = networkManager.DetachInstanceAdapters(ctx, connect.NewRequest(&networkmanager.DetachInstanceAdaptersRequest{
		InstanceId: command.ID,
	}))
	if err != nil {
		return DeleteContainerResult{}, managerError("networkManager.DetachInstanceAdapters", err)
	}

	_, err = containerManager.DeleteContainer(ctx, connect.NewRequest(&containermanager.DeleteContainerRequest{
		Id: command.ID,
	}))
	if err != nil {
		return DeleteContainerResult{}, managerError("containerManager.DeleteContainer", err)
	}

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return DeleteContainerResult{}, fmt.Errorf("creating db context: %w", err)
	}

	containerID, err := uuid.Parse(command.ID)
	if err != nil {
		return DeleteContainerResult{}, fmt.Errorf("invalid id %q: %w", command.ID, err)
	}

	container, err := dbContext.Containers().Find(ctx, containerID)
	if errors.Is(err, models.ErrContainerNotFound) {
		logging.FromContext(ctx).Warnf("container %s has no agent record, delete is satisfied", command.ID)
		return DeleteContainerResult{}, nil
	}

	if err != nil {
		return DeleteContainerResult{}, fmt.Errorf("getting container: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithContainerID(container.GetID()))
	if err != nil {
		return DeleteContainerResult{}, fmt.Errorf("getting network adapters: %w", err)
	}

	networkIDs, err := removeAdapters(ctx, dbContext, networkManager, adapters, networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN)
	if err != nil {
		return DeleteContainerResult{}, err
	}

	dbContext.Containers().Delete(container)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteContainerResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.reconciler.RemoveUnusedNetworks(ctx, networkIDs)

	h.eventFanout.Publish(instanceDeletedEvent(h.clock, command.ID))

	return DeleteContainerResult{}, nil
}

type OpenContainerSerialConsoleCommand struct {
	InstanceID uuid.UUID
}

type OpenContainerSerialConsoleResult struct {
	Port int
}

type OpenContainerSerialConsoleHandler struct {
	terminalService services.TerminalService
	endpoints       services.Endpoints
}

func NewOpenContainerSerialConsoleHandler(terminalService services.TerminalService, endpoints services.Endpoints) *OpenContainerSerialConsoleHandler {
	return &OpenContainerSerialConsoleHandler{
		terminalService: terminalService,
		endpoints:       endpoints,
	}
}

func (h *OpenContainerSerialConsoleHandler) Handle(ctx context.Context, command OpenContainerSerialConsoleCommand) (OpenContainerSerialConsoleResult, error) {
	port, err := waitForSerialConsole(ctx, h.terminalService, command.InstanceID, func(ctx context.Context) error {
		containerManager, containerManagerConn, err := h.endpoints.ContainerManager()
		if err != nil {
			return err
		}
		defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

		_, err = containerManager.StartTerminalServer(ctx, connect.NewRequest(&containermanager.StartTerminalServerRequest{
			ContainerId: command.InstanceID.String(),
		}))
		if err != nil {
			return managerError("containerManager.StartTerminalServer", err)
		}

		return nil
	})
	if err != nil {
		return OpenContainerSerialConsoleResult{}, err
	}

	return OpenContainerSerialConsoleResult{Port: port}, nil
}
