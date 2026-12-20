package commands

import (
	"beanstack/api/networkmanager"
	"beanstack/api/qemumanager"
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

type CreateVMCommand struct {
	ID               uuid.UUID
	Image            string
	CPUCores         uint32
	RAMBytes         uint64
	DiskBytes        uint64
	ReadonlyDisk     bool
	Networks         []NetworkInfo
	CloudInit        CloudInit
	StartImmediately bool
	SerialNumber     string
}

type CreateVMResult struct{}

type CreateVMHandler struct {
	dbFactory  db.Factory
	reconciler reconciler.Reconciler
}

func NewCreateVMHandler(dbFactory db.Factory, reconciler reconciler.Reconciler) *CreateVMHandler {
	return &CreateVMHandler{
		dbFactory:  dbFactory,
		reconciler: reconciler,
	}
}

func (h *CreateVMHandler) Handle(ctx context.Context, command CreateVMCommand) (CreateVMResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return CreateVMResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", command.ID))

	networkAdapters := make([]*models.NetworkAdapter, 0, len(command.Networks))
	networkAdapterIDs := make([]uuid.UUID, 0, len(command.Networks))

	for _, networkInfo := range command.Networks {
		network, err := resolveNetwork(ctx, dbContext, networkInfo)
		if err != nil {
			return CreateVMResult{}, fmt.Errorf("resolving network: %w", err)
		}

		adapterKey := random.AlphaNumeric(netdev.KeyLength)
		networkAdapter := models.NewVMNetworkAdapter(networkInfo.AdapterID, command.ID, network.GetID(), adapterKey, networkInfo.MACAddress, networkInfo.FixedAddresses, networkInfo.FloatingAddresses, networkInfo.AdapterConfigVersion)
		networkAdapters = append(networkAdapters, networkAdapter)
		networkAdapterIDs = append(networkAdapterIDs, networkAdapter.GetID())
	}

	vm := models.NewVM(
		command.ID,
		command.CPUCores,
		command.RAMBytes,
		command.DiskBytes,
		command.ReadonlyDisk,
		command.Image,
		networkAdapterIDs,
		command.CloudInit.Meta,
		command.CloudInit.Vendor,
		command.CloudInit.User,
		command.CloudInit.Network,
		sharedTypes.VMStateStopped,
		command.SerialNumber,
	)

	dbContext.Vms().Insert(vm)

	for _, networkAdapter := range networkAdapters {
		dbContext.NetworkAdapters().Insert(networkAdapter)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return CreateVMResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.reconciler.CreateVM(ctx, command.ID, command.StartImmediately)

	return CreateVMResult{}, nil
}

type StartVMCommand struct {
	ID      string
	Volumes []*types.VmVolumeInfo
}

type StartVMResult struct{}

type StartVMHandler struct {
	endpoints services.Endpoints
}

func NewStartVMHandler(endpoints services.Endpoints) *StartVMHandler {
	return &StartVMHandler{
		endpoints: endpoints,
	}
}

func (h *StartVMHandler) Handle(ctx context.Context, command StartVMCommand) (StartVMResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", command.ID))

	realized, err := realizeVolumes(ctx, h.endpoints, command.Volumes)
	if err != nil {
		return StartVMResult{}, err
	}

	volumes := make([]*qemumanager.VolumeInfo, 0, len(realized))
	for _, volume := range realized {
		if volume.Content != types.VolumeContent_VOLUME_CONTENT_BLOCK {
			return StartVMResult{}, fmt.Errorf("a vm can only consume block volumes, got %s", volume.Content)
		}

		volumes = append(volumes, &qemumanager.VolumeInfo{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
	}

	qemuManager, qemuManagerConn, err := h.endpoints.QemuManager()
	if err != nil {
		return StartVMResult{}, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.StartVM(ctx, connect.NewRequest(&qemumanager.StartVMRequest{
		Id:      command.ID,
		Volumes: volumes,
	}))
	if err != nil {
		return StartVMResult{}, managerError("qemuManager.StartVM", err)
	}

	return StartVMResult{}, nil
}

type StopVMCommand struct {
	ID string
}

type StopVMResult struct{}

type StopVMHandler struct {
	endpoints services.Endpoints
}

func NewStopVMHandler(endpoints services.Endpoints) *StopVMHandler {
	return &StopVMHandler{
		endpoints: endpoints,
	}
}

func (h *StopVMHandler) Handle(ctx context.Context, command StopVMCommand) (StopVMResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", command.ID))

	qemuManager, qemuManagerConn, err := h.endpoints.QemuManager()
	if err != nil {
		return StopVMResult{}, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.StopVM(ctx, connect.NewRequest(&qemumanager.StopVMRequest{
		Id: command.ID,
	}))
	if err != nil {
		return StopVMResult{}, managerError("qemuManager.StopVM", err)
	}

	return StopVMResult{}, nil
}

type RestartVMCommand struct {
	ID string
}

type RestartVMResult struct{}

type RestartVMHandler struct {
	endpoints services.Endpoints
}

func NewRestartVMHandler(endpoints services.Endpoints) *RestartVMHandler {
	return &RestartVMHandler{
		endpoints: endpoints,
	}
}

func (h *RestartVMHandler) Handle(ctx context.Context, command RestartVMCommand) (RestartVMResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", command.ID))

	qemuManager, qemuManagerConn, err := h.endpoints.QemuManager()
	if err != nil {
		return RestartVMResult{}, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.RestartVM(ctx, connect.NewRequest(&qemumanager.RestartVMRequest{
		Id: command.ID,
	}))
	if err != nil {
		return RestartVMResult{}, managerError("qemuManager.RestartVM", err)
	}

	return RestartVMResult{}, nil
}

type DeleteVMCommand struct {
	ID string
}

type DeleteVMResult struct{}

type DeleteVMHandler struct {
	dbFactory   db.Factory
	reconciler  reconciler.Reconciler
	eventFanout fanout.Fanout[*types.Event]
	clock       clock.Service
	endpoints   services.Endpoints
}

func NewDeleteVMHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, eventFanout fanout.Fanout[*types.Event], clk clock.Service, endpoints services.Endpoints) *DeleteVMHandler {
	return &DeleteVMHandler{
		dbFactory:   dbFactory,
		reconciler:  reconciler,
		eventFanout: eventFanout,
		clock:       clk,
		endpoints:   endpoints,
	}
}

func (h *DeleteVMHandler) Handle(ctx context.Context, command DeleteVMCommand) (DeleteVMResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", command.ID))

	qemuManager, qemuManagerConn, err := h.endpoints.QemuManager()
	if err != nil {
		return DeleteVMResult{}, err
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	_, err = qemuManager.DeleteVM(ctx, connect.NewRequest(&qemumanager.DeleteVMRequest{
		Id: command.ID,
	}))
	if err != nil {
		return DeleteVMResult{}, managerError("qemuManager.DeleteVM", err)
	}

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return DeleteVMResult{}, fmt.Errorf("creating db context: %w", err)
	}

	vmID, err := uuid.Parse(command.ID)
	if err != nil {
		return DeleteVMResult{}, fmt.Errorf("invalid id %q: %w", command.ID, err)
	}

	vm, err := dbContext.Vms().Find(ctx, vmID)
	if errors.Is(err, models.ErrVMNotFound) {
		logging.FromContext(ctx).Warnf("vm %s has no agent record, delete is satisfied", command.ID)
		return DeleteVMResult{}, nil
	}

	if err != nil {
		return DeleteVMResult{}, fmt.Errorf("getting vm: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithVMID(vm.GetID()))
	if err != nil {
		return DeleteVMResult{}, fmt.Errorf("getting network adapters: %w", err)
	}

	networkManager, networkManagerConn, err := h.endpoints.NetworkManager()
	if err != nil {
		return DeleteVMResult{}, err
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkIDs, err := removeAdapters(ctx, dbContext, networkManager, adapters, networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP)
	if err != nil {
		return DeleteVMResult{}, err
	}

	dbContext.Vms().Delete(vm)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteVMResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.reconciler.RemoveUnusedNetworks(ctx, networkIDs)

	h.eventFanout.Publish(instanceDeletedEvent(h.clock, command.ID))

	return DeleteVMResult{}, nil
}

type OpenVMSerialConsoleCommand struct {
	InstanceID uuid.UUID
}

type OpenVMSerialConsoleResult struct {
	Port int
}

type OpenVMSerialConsoleHandler struct {
	terminalService services.TerminalService
	endpoints       services.Endpoints
}

func NewOpenVMSerialConsoleHandler(terminalService services.TerminalService, endpoints services.Endpoints) *OpenVMSerialConsoleHandler {
	return &OpenVMSerialConsoleHandler{
		terminalService: terminalService,
		endpoints:       endpoints,
	}
}

func (h *OpenVMSerialConsoleHandler) Handle(ctx context.Context, command OpenVMSerialConsoleCommand) (OpenVMSerialConsoleResult, error) {
	port, err := waitForSerialConsole(ctx, h.terminalService, command.InstanceID, func(ctx context.Context) error {
		qemuManager, qemuManagerConn, err := h.endpoints.QemuManager()
		if err != nil {
			return err
		}
		defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

		_, err = qemuManager.StartTerminalServer(ctx, connect.NewRequest(&qemumanager.StartTerminalServerRequest{
			VmId: command.InstanceID.String(),
		}))
		if err != nil {
			return managerError("qemuManager.StartTerminalServer", err)
		}

		return nil
	})
	if err != nil {
		return OpenVMSerialConsoleResult{}, err
	}

	return OpenVMSerialConsoleResult{Port: port}, nil
}
