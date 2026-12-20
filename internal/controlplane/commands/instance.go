package commands

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

type InstanceDetails interface {
	instanceDetails()
}

type CloudInit struct {
	Meta    string
	Vendor  string
	User    string
	Network string
}

type VMDetails struct {
	CloudInit CloudInit
}

func (VMDetails) instanceDetails() {}

type MicroVMDetails struct {
	Kernel    string
	CloudInit CloudInit
}

func (MicroVMDetails) instanceDetails() {}

type ContainerDetails struct {
	Process *models.ContainerDetailsProcess
}

func (ContainerDetails) instanceDetails() {}

type CreateInstanceNetwork struct {
	Identifier string
	MacAddress string
	Addresses  []string
	Aliases    []string
}

type CreateInstanceCommand struct {
	ID              uuid.UUID
	Name            string
	Image           string
	Arch            string
	NodePool        string
	SchedulingGroup string
	CPUCount        uint32
	RAMBytes        uint64
	DiskBytes       uint64
	ReadonlyDisk    bool
	DesiredState    models.InstanceState
	Networks        []CreateInstanceNetwork
	Details         InstanceDetails
}

type CreateInstanceResult struct {
	ID uuid.UUID
}

type CreateInstanceHandler struct {
	dbFactory        db.Factory
	reconciler       reconciler.Reconciler
	identifierLookup services.IdentifierLookup
}

func NewCreateInstanceHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, identifierLookup services.IdentifierLookup) *CreateInstanceHandler {
	return &CreateInstanceHandler{
		dbFactory:        dbFactory,
		reconciler:       reconciler,
		identifierLookup: identifierLookup,
	}
}

func (h *CreateInstanceHandler) Handle(ctx context.Context, command CreateInstanceCommand) (CreateInstanceResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return CreateInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	networks, err := h.loadRequestedNetworks(ctx, dbContext, command.Networks)
	if err != nil {
		return CreateInstanceResult{}, err
	}

	node, err := findNodeThatFits(ctx, dbContext, command, networks)
	if err != nil {
		return CreateInstanceResult{}, err
	}

	err = h.createPendingInstance(ctx, command, networks, node)
	if err != nil {
		return CreateInstanceResult{}, fmt.Errorf("creating pending instance: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", command.ID))

	err = confirmInstance(ctx, dbContext, command.ID)
	if err != nil {
		return CreateInstanceResult{}, err
	}

	h.handInstanceToReconciler(ctx, command.ID)

	return CreateInstanceResult{ID: command.ID}, nil
}

func (h *CreateInstanceHandler) loadRequestedNetworks(
	ctx context.Context,
	dbContext db.Context,
	requested []CreateInstanceNetwork,
) ([]*models.Network, error) {
	networkIDs, err := h.resolveNetworkIDs(ctx, requested)
	if err != nil {
		return nil, err
	}

	return loadNetworksInOrder(ctx, dbContext, networkIDs)
}

func findNodeThatFits(
	ctx context.Context,
	dbContext db.Context,
	command CreateInstanceCommand,
	networks []*models.Network,
) (*models.Node, error) {
	pinnedNode, err := resolveNodePin(networkNodePins(networks))
	if err != nil {
		return nil, err
	}

	schedulingFilter := repositories.SchedulingFilter{
		Arch:            command.Arch,
		NodePool:        command.NodePool,
		SchedulingGroup: command.SchedulingGroup,
		CPUCount:        command.CPUCount,
		RAMBytes:        command.RAMBytes,
		DiskBytes:       command.DiskBytes,
		NodeID:          pinnedNode,
	}

	node, err := dbContext.Nodes().FindNodeForScheduling(ctx, schedulingFilter)
	if errors.Is(err, models.ErrNodeNotFound) {
		return nil, models.ErrInsufficientCapacity
	} else if err != nil {
		return nil, fmt.Errorf("finding node for scheduling: %w", err)
	}

	return node, nil
}

func confirmInstance(ctx context.Context, dbContext db.Context, instanceID uuid.UUID) error {
	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return fmt.Errorf("getting instance: %w", err)
	}

	instance.SetReservationStatus(models.ReservationStatusConfirmed)
	dbContext.Instances().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func (h *CreateInstanceHandler) handInstanceToReconciler(ctx context.Context, instanceID uuid.UUID) {
	h.reconciler.CreateInstance(ctx, instanceID)
}

func (h *CreateInstanceHandler) resolveNetworkIDs(ctx context.Context, networks []CreateInstanceNetwork) ([]uuid.UUID, error) {
	networkIDs := make([]uuid.UUID, 0, len(networks))

	for _, networkInfo := range networks {
		networkID, err := h.identifierLookup.NetworkID(ctx, networkInfo.Identifier)
		if err != nil {
			return nil, fmt.Errorf("getting network id: %w", err)
		}

		if slices.Contains(networkIDs, networkID) {
			return nil, fmt.Errorf("network %q: %w", networkInfo.Identifier, models.ErrNetworkListedTwice)
		}

		networkIDs = append(networkIDs, networkID)
	}

	return networkIDs, nil
}

type nodePin struct {
	nodeID uuid.UUID
	source string
}

func loadNetworksInOrder(ctx context.Context, dbContext db.Context, networkIDs []uuid.UUID) ([]*models.Network, error) {
	listed, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithIDs(networkIDs))
	if err != nil {
		return nil, fmt.Errorf("getting networks: %w", err)
	}

	byID := make(map[uuid.UUID]*models.Network, len(listed))
	for _, network := range listed {
		byID[network.GetID()] = network
	}

	networks := make([]*models.Network, 0, len(networkIDs))

	for _, networkID := range networkIDs {
		network, ok := byID[networkID]
		if !ok {
			return nil, fmt.Errorf("network %s: %w", networkID, models.ErrNetworkNotFound)
		}

		networks = append(networks, network)
	}

	return networks, nil
}

func networkNodePins(networks []*models.Network) []nodePin {
	var pins []nodePin

	for _, network := range networks {
		if network.GetNodeID() == nil {
			continue
		}

		pins = append(pins, nodePin{
			nodeID: *network.GetNodeID(),
			source: fmt.Sprintf("network %q", network.GetName()),
		})
	}

	return pins
}

func resolveNodePin(pins []nodePin) (*uuid.UUID, error) {
	if len(pins) == 0 {
		return nil, nil
	}

	first := pins[0]
	for _, pin := range pins[1:] {
		if pin.nodeID != first.nodeID {
			return nil, fmt.Errorf("%s and %s: %w", first.source, pin.source, models.ErrConflictingNodePins)
		}
	}

	return &first.nodeID, nil
}

func (h *CreateInstanceHandler) createPendingInstance(ctx context.Context, command CreateInstanceCommand, networks []*models.Network, node *models.Node) error {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := newPendingInstance(ctx, h.identifierLookup, command, networks, node)
	if err != nil {
		return err
	}

	reserveCapacityOnNode(dbContext, node, command)
	dbContext.Instances().Insert(instance)

	err = h.attachNetworksToInstance(ctx, dbContext, instance, command.Networks, networks)
	if err != nil {
		return err
	}

	trackInstanceReconciliation(dbContext, instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func newPendingInstance(
	ctx context.Context,
	identifierCache services.IdentifierLookup,
	command CreateInstanceCommand,
	networks []*models.Network,
	node *models.Node,
) (*models.Instance, error) {
	imageID, err := identifierCache.ImageID(ctx, command.Image)
	if err != nil {
		return nil, fmt.Errorf("looking up image id: %w", err)
	}

	details, err := instanceDetailsOf(ctx, identifierCache, command.Details)
	if err != nil {
		return nil, err
	}

	networkIDs := make([]uuid.UUID, 0, len(networks))
	for _, network := range networks {
		networkIDs = append(networkIDs, network.GetID())
	}

	return models.NewInstance(
		command.ID,
		command.Name,
		command.DesiredState,
		node.GetID(),
		imageID,
		command.NodePool,
		command.Arch,
		command.SchedulingGroup,
		command.CPUCount,
		command.RAMBytes,
		command.DiskBytes,
		command.ReadonlyDisk,
		networkIDs,
		details,
		uuid.New().String(),
	), nil
}

func reserveCapacityOnNode(dbContext db.Context, node *models.Node, command CreateInstanceCommand) {
	node.SetCPUCountReserved(node.GetCPUCountReserved() + command.CPUCount)
	node.SetRAMBytesReserved(node.GetRAMBytesReserved() + command.RAMBytes)
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() + command.DiskBytes)

	dbContext.Nodes().Update(node)
}

func (h *CreateInstanceHandler) attachNetworksToInstance(
	ctx context.Context,
	dbContext db.Context,
	instance *models.Instance,
	requested []CreateInstanceNetwork,
	networks []*models.Network,
) error {
	for i, network := range networks {
		addresses, err := services.ReserveIPAddresses(ctx, h.dbFactory, network, requested[i].Addresses)
		if err != nil {
			return fmt.Errorf("reserving addresses on network %s: %w", network.GetName(), err)
		}

		networkAdapter := models.NewNetworkAdapter(
			instance.GetID(),
			network.GetID(),
			requested[i].MacAddress,
			requested[i].Aliases,
		)
		dbContext.NetworkAdapters().Insert(networkAdapter)

		for _, address := range addresses {
			address.SetNetworkAdapterID(pointer.To(networkAdapter.GetID()))
			dbContext.IPAddresses().Update(address)
		}
	}

	return nil
}

func trackInstanceReconciliation(dbContext db.Context, instance *models.Instance) {
	reconciliationState := models.NewInstanceReconciliationState(instance.GetID(), -1)
	dbContext.InstanceReconciliationStates().Upsert(reconciliationState)
}

func instanceDetailsOf(ctx context.Context, identifierCache services.IdentifierLookup, details InstanceDetails) (models.InstanceDetails, error) {
	switch details := details.(type) {
	case VMDetails:
		return models.NewVMDetails(
			details.CloudInit.Meta,
			details.CloudInit.Vendor,
			details.CloudInit.User,
			details.CloudInit.Network,
		), nil

	case MicroVMDetails:
		kernelImageID, err := identifierCache.ImageID(ctx, details.Kernel)
		if err != nil {
			return nil, fmt.Errorf("looking up kernel image id: %w", err)
		}

		return models.NewMicroVMDetails(
			kernelImageID,
			details.CloudInit.Meta,
			details.CloudInit.Vendor,
			details.CloudInit.User,
			details.CloudInit.Network,
		), nil

	case ContainerDetails:
		return models.NewContainerDetails(details.Process), nil

	default:
		return nil, fmt.Errorf("unsupported instance details type: %T", details)
	}
}

type StartInstanceCommand struct {
	Identifier string
}

type StartInstanceResult struct{}

type StartInstanceHandler struct {
	dbFactory         db.Factory
	identifierLookup  services.IdentifierLookup
	tlsConfigProvider tlsConfig.Provider
}

func NewStartInstanceHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup, tlsConfigProvider tlsConfig.Provider) *StartInstanceHandler {
	return &StartInstanceHandler{
		dbFactory:         dbFactory,
		identifierLookup:  identifierLookup,
		tlsConfigProvider: tlsConfigProvider,
	}
}

func (h *StartInstanceHandler) Handle(ctx context.Context, command StartInstanceCommand) (StartInstanceResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return StartInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstance(ctx, h.identifierLookup, dbContext, command.Identifier)
	if err != nil {
		return StartInstanceResult{}, err
	}

	instanceID := instance.GetID()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	volumeInfos, err := buildVMVolumeInfos(ctx, dbContext, instanceID)
	if err != nil {
		return StartInstanceResult{}, fmt.Errorf("building volume infos: %w", err)
	}

	instance.SetDesiredState(models.InstanceStateRunning)
	dbContext.Instances().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return StartInstanceResult{}, fmt.Errorf("saving changes: %w", err)
	}

	node, err := findNode(ctx, dbContext, instance.GetNodeID())
	if err != nil {
		return StartInstanceResult{}, err
	}

	conn, err := agentConnection(h.tlsConfigProvider, node)
	if err != nil {
		return StartInstanceResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case models.InstanceKindVM:
		agentClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.StartVM(ctx, connect.NewRequest(&agent.StartVMRequest{
			VmId:    instanceID.String(),
			Volumes: volumeInfos,
		}))

	case models.InstanceKindMicroVM:
		agentClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.StartMicroVM(ctx, connect.NewRequest(&agent.StartMicroVMRequest{
			MicroVmId: instanceID.String(),
			Volumes:   volumeInfos,
		}))

	case models.InstanceKindContainer:
		agentClient := managementconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.StartContainer(ctx, connect.NewRequest(&agent.StartContainerRequest{
			ContainerId: instanceID.String(),
			Volumes:     volumeInfos,
		}))

	default:
		return StartInstanceResult{}, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	if err != nil {
		return StartInstanceResult{}, fmt.Errorf("calling agent to start instance: %w", err)
	}

	return StartInstanceResult{}, nil
}

func buildVMVolumeInfos(ctx context.Context, dbContext db.Context, instanceID uuid.UUID) ([]*types.VmVolumeInfo, error) {
	volumes, err := dbContext.Volumes().List(ctx, repositories.NewVolumeFilter().WithAttachedInstanceID(instanceID))
	if err != nil {
		return nil, fmt.Errorf("listing attached volumes: %w", err)
	}

	volumeInfos := make([]*types.VmVolumeInfo, 0, len(volumes))
	for _, volume := range volumes {
		content, err := volumeContentProtoOf(volume.GetContent())
		if err != nil {
			return nil, err
		}

		pool, err := dbContext.Pools().Find(ctx, volume.GetPoolID())
		if err != nil {
			return nil, fmt.Errorf("getting pool of volume %s: %w", volume.GetID(), err)
		}

		volumeInfo := &types.VmVolumeInfo{
			VolumeId:    volume.GetID().String(),
			PoolId:      pool.GetID().String(),
			Serial:      volume.GetSerial(),
			Content:     content,
			Destination: pointer.DerefOrZero(volume.GetDestination()),
		}

		switch pool.GetDriver() {
		case models.PoolDriverLocal:
			volumeInfo.Driver = &types.VmVolumeInfo_Local{Local: &types.LocalVolumeDriver{}}

		case models.PoolDriverCeph:
			return nil, models.ErrCephVolumeDriverUnimplemented

		default:
			return nil, fmt.Errorf("unknown pool driver: %s", pool.GetDriver())
		}

		volumeInfos = append(volumeInfos, volumeInfo)
	}

	return volumeInfos, nil
}

func volumeContentProtoOf(content models.VolumeContent) (types.VolumeContent, error) {
	switch content {
	case models.VolumeContentBlock:
		return types.VolumeContent_VOLUME_CONTENT_BLOCK, nil

	case models.VolumeContentFilesystem:
		return types.VolumeContent_VOLUME_CONTENT_FILESYSTEM, nil

	default:
		return 0, fmt.Errorf("unknown volume content: %s", content)
	}
}

type RestartInstanceCommand struct {
	Identifier string
}

type RestartInstanceResult struct{}

type RestartInstanceHandler struct {
	dbFactory         db.Factory
	identifierLookup  services.IdentifierLookup
	tlsConfigProvider tlsConfig.Provider
}

func NewRestartInstanceHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup, tlsConfigProvider tlsConfig.Provider) *RestartInstanceHandler {
	return &RestartInstanceHandler{
		dbFactory:         dbFactory,
		identifierLookup:  identifierLookup,
		tlsConfigProvider: tlsConfigProvider,
	}
}

func (h *RestartInstanceHandler) Handle(ctx context.Context, command RestartInstanceCommand) (RestartInstanceResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return RestartInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstance(ctx, h.identifierLookup, dbContext, command.Identifier)
	if err != nil {
		return RestartInstanceResult{}, err
	}

	instanceID := instance.GetID()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	node, err := findNode(ctx, dbContext, instance.GetNodeID())
	if err != nil {
		return RestartInstanceResult{}, err
	}

	conn, err := agentConnection(h.tlsConfigProvider, node)
	if err != nil {
		return RestartInstanceResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case models.InstanceKindVM:
		agentClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.RestartVM(ctx, connect.NewRequest(&agent.RestartVMRequest{
			VmId: instanceID.String(),
		}))

	case models.InstanceKindMicroVM:
		agentClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.RestartMicroVM(ctx, connect.NewRequest(&agent.RestartMicroVMRequest{
			MicroVmId: instanceID.String(),
		}))

	case models.InstanceKindContainer:
		agentClient := managementconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.RestartContainer(ctx, connect.NewRequest(&agent.RestartContainerRequest{
			ContainerId: instanceID.String(),
		}))

	default:
		return RestartInstanceResult{}, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	if err != nil {
		return RestartInstanceResult{}, fmt.Errorf("calling agent to restart instance: %w", err)
	}

	return RestartInstanceResult{}, nil
}

type StopInstanceCommand struct {
	Identifier string
}

type StopInstanceResult struct{}

type StopInstanceHandler struct {
	dbFactory         db.Factory
	identifierLookup  services.IdentifierLookup
	tlsConfigProvider tlsConfig.Provider
}

func NewStopInstanceHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup, tlsConfigProvider tlsConfig.Provider) *StopInstanceHandler {
	return &StopInstanceHandler{
		dbFactory:         dbFactory,
		identifierLookup:  identifierLookup,
		tlsConfigProvider: tlsConfigProvider,
	}
}

func (h *StopInstanceHandler) Handle(ctx context.Context, command StopInstanceCommand) (StopInstanceResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return StopInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstance(ctx, h.identifierLookup, dbContext, command.Identifier)
	if err != nil {
		return StopInstanceResult{}, err
	}

	instanceID := instance.GetID()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	instance.SetDesiredState(models.InstanceStateStopped)
	dbContext.Instances().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return StopInstanceResult{}, fmt.Errorf("saving changes: %w", err)
	}

	node, err := findNode(ctx, dbContext, instance.GetNodeID())
	if err != nil {
		return StopInstanceResult{}, err
	}

	conn, err := agentConnection(h.tlsConfigProvider, node)
	if err != nil {
		return StopInstanceResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case models.InstanceKindVM:
		agentClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.StopVM(ctx, connect.NewRequest(&agent.StopVMRequest{
			VmId: instanceID.String(),
		}))

	case models.InstanceKindMicroVM:
		agentClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.StopMicroVM(ctx, connect.NewRequest(&agent.StopMicroVMRequest{
			MicroVmId: instanceID.String(),
		}))

	case models.InstanceKindContainer:
		agentClient := managementconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.StopContainer(ctx, connect.NewRequest(&agent.StopContainerRequest{
			ContainerId: instanceID.String(),
		}))

	default:
		return StopInstanceResult{}, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	if err != nil {
		return StopInstanceResult{}, fmt.Errorf("calling agent to stop instance: %w", err)
	}

	return StopInstanceResult{}, nil
}

type DeleteInstanceCommand struct {
	Identifier string
	Force      bool
}

type DeleteInstanceResult struct{}

type DeleteInstanceHandler struct {
	dbFactory         db.Factory
	identifierLookup  services.IdentifierLookup
	tlsConfigProvider tlsConfig.Provider
}

func NewDeleteInstanceHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup, tlsConfigProvider tlsConfig.Provider) *DeleteInstanceHandler {
	return &DeleteInstanceHandler{
		dbFactory:         dbFactory,
		identifierLookup:  identifierLookup,
		tlsConfigProvider: tlsConfigProvider,
	}
}

func (h *DeleteInstanceHandler) Handle(ctx context.Context, command DeleteInstanceCommand) (DeleteInstanceResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return DeleteInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstance(ctx, h.identifierLookup, dbContext, command.Identifier)
	if err != nil {
		return DeleteInstanceResult{}, err
	}

	if !command.Force && instance.GetDesiredState() != models.InstanceStateStopped {
		return DeleteInstanceResult{}, models.ErrInstanceNotStopped
	}

	instanceID := instance.GetID()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	node, err := findNode(ctx, dbContext, instance.GetNodeID())
	if err != nil {
		return DeleteInstanceResult{}, err
	}

	conn, err := agentConnection(h.tlsConfigProvider, node)
	if err != nil {
		return DeleteInstanceResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case models.InstanceKindVM:
		agentClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		if command.Force {
			_, err = agentClient.StopVM(ctx, connect.NewRequest(&agent.StopVMRequest{
				VmId: instanceID.String(),
			}))
			if err != nil {
				return DeleteInstanceResult{}, fmt.Errorf("calling agent to stop vm: %w", err)
			}
		}

		_, err = agentClient.DeleteVM(ctx, connect.NewRequest(&agent.DeleteVMRequest{
			VmId: instanceID.String(),
		}))
		if err != nil {
			return DeleteInstanceResult{}, fmt.Errorf("calling agent to delete vm: %w", err)
		}

	case models.InstanceKindMicroVM:
		agentClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		if command.Force {
			_, err = agentClient.StopMicroVM(ctx, connect.NewRequest(&agent.StopMicroVMRequest{
				MicroVmId: instanceID.String(),
			}))
			if err != nil {
				return DeleteInstanceResult{}, fmt.Errorf("calling agent to stop microvm: %w", err)
			}
		}

		_, err = agentClient.DeleteMicroVM(ctx, connect.NewRequest(&agent.DeleteMicroVMRequest{
			MicroVmId: instanceID.String(),
		}))
		if err != nil {
			return DeleteInstanceResult{}, fmt.Errorf("calling agent to delete microvm: %w", err)
		}

	case models.InstanceKindContainer:
		agentClient := managementconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		if command.Force {
			_, err = agentClient.StopContainer(ctx, connect.NewRequest(&agent.StopContainerRequest{
				ContainerId: instanceID.String(),
			}))
			if err != nil {
				return DeleteInstanceResult{}, fmt.Errorf("calling agent to stop container: %w", err)
			}
		}

		_, err = agentClient.DeleteContainer(ctx, connect.NewRequest(&agent.DeleteContainerRequest{
			ContainerId: instanceID.String(),
		}))
		if err != nil {
			return DeleteInstanceResult{}, fmt.Errorf("calling agent to delete container: %w", err)
		}

	default:
		return DeleteInstanceResult{}, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	networkAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instanceID))
	if err != nil {
		return DeleteInstanceResult{}, fmt.Errorf("listing network adapters: %w", err)
	}

	for _, networkAdapter := range networkAdapters {
		dbContext.NetworkAdapters().Delete(networkAdapter)
	}

	node.SetCPUCountReserved(node.GetCPUCountReserved() - instance.GetCPUCount())
	node.SetRAMBytesReserved(node.GetRAMBytesReserved() - instance.GetRAMBytes())
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() - instance.GetDiskBytes())
	dbContext.Nodes().Update(node)

	dbContext.Instances().Delete(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteInstanceResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return DeleteInstanceResult{}, nil
}

type OpenSerialConsoleCommand struct {
	Identifier string
}

type OpenSerialConsoleResult struct {
	Host string
	Port int32
}

type OpenSerialConsoleHandler struct {
	dbFactory         db.Factory
	identifierLookup  services.IdentifierLookup
	tlsConfigProvider tlsConfig.Provider
}

func NewOpenSerialConsoleHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup, tlsConfigProvider tlsConfig.Provider) *OpenSerialConsoleHandler {
	return &OpenSerialConsoleHandler{
		dbFactory:         dbFactory,
		identifierLookup:  identifierLookup,
		tlsConfigProvider: tlsConfigProvider,
	}
}

func (h *OpenSerialConsoleHandler) Handle(ctx context.Context, command OpenSerialConsoleCommand) (OpenSerialConsoleResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return OpenSerialConsoleResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstance(ctx, h.identifierLookup, dbContext, command.Identifier)
	if err != nil {
		return OpenSerialConsoleResult{}, err
	}

	instanceID := instance.GetID()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	node, err := findNode(ctx, dbContext, instance.GetNodeID())
	if err != nil {
		return OpenSerialConsoleResult{}, err
	}

	conn, err := agentConnection(h.tlsConfigProvider, node)
	if err != nil {
		return OpenSerialConsoleResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	var port int32

	switch instance.GetKind() {
	case models.InstanceKindVM:
		vmClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		agentResponse, err := vmClient.OpenSerialConsole(ctx, connect.NewRequest(&agent.OpenVmSerialConsoleRequest{
			InstanceId: instanceID.String(),
		}))
		if err != nil {
			return OpenSerialConsoleResult{}, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.Msg.GetPort()

	case models.InstanceKindMicroVM:
		microVMClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		agentResponse, err := microVMClient.OpenSerialConsole(ctx, connect.NewRequest(&agent.OpenMicrovmSerialConsoleRequest{
			InstanceId: instanceID.String(),
		}))
		if err != nil {
			return OpenSerialConsoleResult{}, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.Msg.GetPort()

	case models.InstanceKindContainer:
		containerClient := managementconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		agentResponse, err := containerClient.OpenSerialConsole(ctx, connect.NewRequest(&agent.OpenContainerConsoleRequest{
			InstanceId: instanceID.String(),
		}))
		if err != nil {
			return OpenSerialConsoleResult{}, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.Msg.GetPort()

	default:
		return OpenSerialConsoleResult{}, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	return OpenSerialConsoleResult{Host: node.GetAddress(), Port: port}, nil
}

func findNode(ctx context.Context, dbContext db.Context, nodeID uuid.UUID) (*models.Node, error) {
	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(nodeID))
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	return node, nil
}

func agentConnection(tlsConfigProvider tlsConfig.Provider, node *models.Node) (*network.ConnectConn, error) {
	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
	}

	return conn, nil
}
