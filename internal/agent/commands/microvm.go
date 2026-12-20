package commands

import (
	"beanstack/api/microvmmanager"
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

type CreateMicroVMCommand struct {
	ID               uuid.UUID
	Image            string
	ImageMetadata    string
	Kernel           string
	InitMode         models.InitMode
	CPUCores         uint32
	RAMBytes         uint64
	DiskBytes        uint64
	ReadonlyDisk     bool
	Networks         []NetworkInfo
	CloudInit        CloudInit
	StartImmediately bool
	SerialNumber     string
}

type CreateMicroVMResult struct{}

type CreateMicroVMHandler struct {
	dbFactory  db.Factory
	reconciler reconciler.Reconciler
}

func NewCreateMicroVMHandler(dbFactory db.Factory, reconciler reconciler.Reconciler) *CreateMicroVMHandler {
	return &CreateMicroVMHandler{
		dbFactory:  dbFactory,
		reconciler: reconciler,
	}
}

func (h *CreateMicroVMHandler) Handle(ctx context.Context, command CreateMicroVMCommand) (CreateMicroVMResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return CreateMicroVMResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", command.ID))

	networkAdapters := make([]*models.NetworkAdapter, 0, len(command.Networks))
	networkAdapterIDs := make([]uuid.UUID, 0, len(command.Networks))

	for _, networkInfo := range command.Networks {
		network, err := resolveNetwork(ctx, dbContext, networkInfo)
		if err != nil {
			return CreateMicroVMResult{}, fmt.Errorf("resolving network: %w", err)
		}

		adapterKey := random.AlphaNumeric(netdev.KeyLength)
		networkAdapter := models.NewMicroVMNetworkAdapter(networkInfo.AdapterID, command.ID, network.GetID(), adapterKey, networkInfo.MACAddress, networkInfo.FixedAddresses, networkInfo.FloatingAddresses, networkInfo.AdapterConfigVersion)
		networkAdapters = append(networkAdapters, networkAdapter)
		networkAdapterIDs = append(networkAdapterIDs, networkAdapter.GetID())
	}

	microVM := models.NewMicroVM(
		command.ID,
		command.CPUCores,
		command.RAMBytes,
		command.DiskBytes,
		command.ReadonlyDisk,
		command.Image,
		networkAdapterIDs,
		command.Kernel,
		command.InitMode,
		command.CloudInit.Meta,
		command.CloudInit.Vendor,
		command.CloudInit.User,
		command.CloudInit.Network,
		command.ImageMetadata,
		sharedTypes.MicroVMStateStopped,
		command.SerialNumber,
	)

	dbContext.MicroVms().Insert(microVM)

	for _, networkAdapter := range networkAdapters {
		dbContext.NetworkAdapters().Insert(networkAdapter)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return CreateMicroVMResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.reconciler.CreateMicroVM(ctx, command.ID, command.StartImmediately)

	return CreateMicroVMResult{}, nil
}

type StartMicroVMCommand struct {
	ID      string
	Volumes []*types.VmVolumeInfo
}

type StartMicroVMResult struct{}

type StartMicroVMHandler struct {
	endpoints services.Endpoints
}

func NewStartMicroVMHandler(endpoints services.Endpoints) *StartMicroVMHandler {
	return &StartMicroVMHandler{
		endpoints: endpoints,
	}
}

func (h *StartMicroVMHandler) Handle(ctx context.Context, command StartMicroVMCommand) (StartMicroVMResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", command.ID))

	realized, err := realizeVolumes(ctx, h.endpoints, command.Volumes)
	if err != nil {
		return StartMicroVMResult{}, err
	}

	volumes := make([]*microvmmanager.VolumeInfo, 0, len(realized))
	for _, volume := range realized {
		if volume.Content != types.VolumeContent_VOLUME_CONTENT_BLOCK {
			return StartMicroVMResult{}, fmt.Errorf("a microvm can only consume block volumes, got %s", volume.Content)
		}

		volumes = append(volumes, &microvmmanager.VolumeInfo{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
	}

	microVMManager, microVMManagerConn, err := h.endpoints.MicroVMManager()
	if err != nil {
		return StartMicroVMResult{}, err
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	_, err = microVMManager.StartVM(ctx, connect.NewRequest(&microvmmanager.StartVMRequest{
		Id:      command.ID,
		Volumes: volumes,
	}))
	if err != nil {
		return StartMicroVMResult{}, managerError("microVMManager.StartVM", err)
	}

	return StartMicroVMResult{}, nil
}

type StopMicroVMCommand struct {
	ID string
}

type StopMicroVMResult struct{}

type StopMicroVMHandler struct {
	endpoints services.Endpoints
}

func NewStopMicroVMHandler(endpoints services.Endpoints) *StopMicroVMHandler {
	return &StopMicroVMHandler{
		endpoints: endpoints,
	}
}

func (h *StopMicroVMHandler) Handle(ctx context.Context, command StopMicroVMCommand) (StopMicroVMResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", command.ID))

	microVMManager, microVMManagerConn, err := h.endpoints.MicroVMManager()
	if err != nil {
		return StopMicroVMResult{}, err
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	_, err = microVMManager.StopVM(ctx, connect.NewRequest(&microvmmanager.StopVMRequest{
		Id: command.ID,
	}))
	if err != nil {
		return StopMicroVMResult{}, managerError("microVMManager.StopVM", err)
	}

	return StopMicroVMResult{}, nil
}

type RestartMicroVMCommand struct {
	ID string
}

type RestartMicroVMResult struct{}

type RestartMicroVMHandler struct {
	endpoints services.Endpoints
}

func NewRestartMicroVMHandler(endpoints services.Endpoints) *RestartMicroVMHandler {
	return &RestartMicroVMHandler{
		endpoints: endpoints,
	}
}

func (h *RestartMicroVMHandler) Handle(ctx context.Context, command RestartMicroVMCommand) (RestartMicroVMResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", command.ID))

	microVMManager, microVMManagerConn, err := h.endpoints.MicroVMManager()
	if err != nil {
		return RestartMicroVMResult{}, err
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	_, err = microVMManager.RestartVM(ctx, connect.NewRequest(&microvmmanager.RestartVMRequest{
		Id: command.ID,
	}))
	if err != nil {
		return RestartMicroVMResult{}, managerError("microVMManager.RestartVM", err)
	}

	return RestartMicroVMResult{}, nil
}

type DeleteMicroVMCommand struct {
	ID string
}

type DeleteMicroVMResult struct{}

type DeleteMicroVMHandler struct {
	dbFactory   db.Factory
	reconciler  reconciler.Reconciler
	eventFanout fanout.Fanout[*types.Event]
	clock       clock.Service
	endpoints   services.Endpoints
}

func NewDeleteMicroVMHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, eventFanout fanout.Fanout[*types.Event], clk clock.Service, endpoints services.Endpoints) *DeleteMicroVMHandler {
	return &DeleteMicroVMHandler{
		dbFactory:   dbFactory,
		reconciler:  reconciler,
		eventFanout: eventFanout,
		clock:       clk,
		endpoints:   endpoints,
	}
}

func (h *DeleteMicroVMHandler) Handle(ctx context.Context, command DeleteMicroVMCommand) (DeleteMicroVMResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", command.ID))

	microVMManager, microVMManagerConn, err := h.endpoints.MicroVMManager()
	if err != nil {
		return DeleteMicroVMResult{}, err
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	_, err = microVMManager.DeleteVM(ctx, connect.NewRequest(&microvmmanager.DeleteVMRequest{
		Id: command.ID,
	}))
	if err != nil {
		return DeleteMicroVMResult{}, managerError("microVMManager.DeleteVM", err)
	}

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return DeleteMicroVMResult{}, fmt.Errorf("creating db context: %w", err)
	}

	microVMID, err := uuid.Parse(command.ID)
	if err != nil {
		return DeleteMicroVMResult{}, fmt.Errorf("invalid id %q: %w", command.ID, err)
	}

	microVM, err := dbContext.MicroVms().Find(ctx, microVMID)
	if errors.Is(err, models.ErrMicroVMNotFound) {
		logging.FromContext(ctx).Warnf("microvm %s has no agent record, delete is satisfied", command.ID)
		return DeleteMicroVMResult{}, nil
	}

	if err != nil {
		return DeleteMicroVMResult{}, fmt.Errorf("getting microvm: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithMicroVMID(microVM.GetID()))
	if err != nil {
		return DeleteMicroVMResult{}, fmt.Errorf("getting network adapters: %w", err)
	}

	networkManager, networkManagerConn, err := h.endpoints.NetworkManager()
	if err != nil {
		return DeleteMicroVMResult{}, err
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkIDs, err := removeAdapters(ctx, dbContext, networkManager, adapters, networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP)
	if err != nil {
		return DeleteMicroVMResult{}, err
	}

	dbContext.MicroVms().Delete(microVM)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteMicroVMResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.reconciler.RemoveUnusedNetworks(ctx, networkIDs)

	h.eventFanout.Publish(instanceDeletedEvent(h.clock, command.ID))

	return DeleteMicroVMResult{}, nil
}

type OpenMicroVMSerialConsoleCommand struct {
	InstanceID uuid.UUID
}

type OpenMicroVMSerialConsoleResult struct {
	Port int
}

type OpenMicroVMSerialConsoleHandler struct {
	terminalService services.TerminalService
	endpoints       services.Endpoints
}

func NewOpenMicroVMSerialConsoleHandler(terminalService services.TerminalService, endpoints services.Endpoints) *OpenMicroVMSerialConsoleHandler {
	return &OpenMicroVMSerialConsoleHandler{
		terminalService: terminalService,
		endpoints:       endpoints,
	}
}

func (h *OpenMicroVMSerialConsoleHandler) Handle(ctx context.Context, command OpenMicroVMSerialConsoleCommand) (OpenMicroVMSerialConsoleResult, error) {
	port, err := waitForSerialConsole(ctx, h.terminalService, command.InstanceID, func(ctx context.Context) error {
		microVMManager, microVMManagerConn, err := h.endpoints.MicroVMManager()
		if err != nil {
			return err
		}
		defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

		_, err = microVMManager.StartTerminalServer(ctx, connect.NewRequest(&microvmmanager.StartTerminalServerRequest{
			VmId: command.InstanceID.String(),
		}))
		if err != nil {
			return managerError("microVMManager.StartTerminalServer", err)
		}

		return nil
	})
	if err != nil {
		return OpenMicroVMSerialConsoleResult{}, err
	}

	return OpenMicroVMSerialConsoleResult{Port: port}, nil
}
