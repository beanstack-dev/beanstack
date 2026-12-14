package commands

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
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
	Process *repositories.ContainerDetailsProcess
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
	DesiredState    repositories.InstanceState
	Networks        []CreateInstanceNetwork
	Details         InstanceDetails
}

type CreateInstanceResult struct {
	ID uuid.UUID
}

func handleCreateInstance(ctx context.Context, command CreateInstanceCommand) (CreateInstanceResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return CreateInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	pins, err := networkNodePins(ctx, scope, dbContext, command.Networks)
	if err != nil {
		return CreateInstanceResult{}, err
	}

	pinnedNode, err := resolveNodePin(pins)
	if err != nil {
		return CreateInstanceResult{}, err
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
	if errors.Is(err, repositories.ErrNodeNotFound) {
		return CreateInstanceResult{}, repositories.ErrInsufficientCapacity
	} else if err != nil {
		return CreateInstanceResult{}, fmt.Errorf("finding node for scheduling: %w", err)
	}

	err = createReservation(ctx, scope, command, node)
	if err != nil {
		return CreateInstanceResult{}, fmt.Errorf("creating reservation: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", command.ID))

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(command.ID))
	if err != nil {
		return CreateInstanceResult{}, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetReservationStatus(repositories.ReservationStatusConfirmed)
	dbContext.Instances().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return CreateInstanceResult{}, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.CreateInstance(ctx, instance.GetID())

	return CreateInstanceResult{ID: instance.GetID()}, nil
}

type nodePin struct {
	nodeID uuid.UUID
	source string
}

func networkNodePins(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	dbContext db.Context,
	networks []CreateInstanceNetwork,
) ([]nodePin, error) {
	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	var pins []nodePin

	for _, networkInfo := range networks {
		networkID, err := identifierCache.NetworkID(ctx, networkInfo.Identifier)
		if err != nil {
			return nil, fmt.Errorf("getting network id: %w", err)
		}

		network, err := dbContext.Networks().Find(ctx, networkID)
		if err != nil {
			return nil, fmt.Errorf("getting network %q: %w", networkInfo.Identifier, err)
		}

		if network.GetNodeID() == nil {
			continue
		}

		pins = append(pins, nodePin{
			nodeID: *network.GetNodeID(),
			source: fmt.Sprintf("network %q", network.GetName()),
		})
	}

	return pins, nil
}

func resolveNodePin(pins []nodePin) (*uuid.UUID, error) {
	if len(pins) == 0 {
		return nil, nil
	}

	first := pins[0]
	for _, pin := range pins[1:] {
		if pin.nodeID != first.nodeID {
			return nil, fmt.Errorf("%s and %s are pinned to different nodes, the instance cannot use both", first.source, pin.source)
		}
	}

	return &first.nodeID, nil
}

func createReservation(ctx context.Context, scope *ioc.DependencyProvider, command CreateInstanceCommand, node *repositories.Node) error {
	innerScope := scope.NewScope()
	defer logging.CloseAndLog(ctx, innerScope, "dependency scope")

	dbFactory := ioc.GetDependency[db.Factory](innerScope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](innerScope)

	imageID, err := identifierCache.ImageID(ctx, command.Image)
	if err != nil {
		return fmt.Errorf("looking up image id: %w", err)
	}

	networkIDs := make([]uuid.UUID, 0, len(command.Networks))
	for _, networkInfo := range command.Networks {
		networkID, err := identifierCache.NetworkID(ctx, networkInfo.Identifier)
		if err != nil {
			return fmt.Errorf("getting network id: %w", err)
		}

		networkIDs = append(networkIDs, networkID)
	}

	networks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithIDs(networkIDs))
	if err != nil {
		return fmt.Errorf("getting networks: %w", err)
	}

	if len(networks) != len(networkIDs) {
		return fmt.Errorf("not all networks exist")
	}

	node.SetCPUCountReserved(node.GetCPUCountReserved() + command.CPUCount)
	node.SetRAMBytesReserved(node.GetRAMBytesReserved() + command.RAMBytes)
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() + command.DiskBytes)

	dbContext.Nodes().Update(node)

	details, err := instanceDetailsOf(ctx, identifierCache, command.Details)
	if err != nil {
		return err
	}

	instance := repositories.NewInstance(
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
	)
	dbContext.Instances().Insert(instance)

	networksByID := make(map[uuid.UUID]*repositories.Network, len(networks))
	for _, network := range networks {
		networksByID[network.GetID()] = network
	}

	for i, networkID := range networkIDs {
		network, ok := networksByID[networkID]
		if !ok {
			return fmt.Errorf("network %s not found", networkID)
		}

		addresses, err := services.ReserveIPAddresses(ctx, scope, network, command.Networks[i].Addresses)
		if err != nil {
			return fmt.Errorf("reserving addresses on network %s: %w", network.GetName(), err)
		}

		networkAdapter := repositories.NewNetworkAdapter(
			instance.GetID(),
			networkID,
			command.Networks[i].MacAddress,
			command.Networks[i].Aliases,
		)
		dbContext.NetworkAdapters().Insert(networkAdapter)

		for _, address := range addresses {
			address.SetNetworkAdapterID(pointer.To(networkAdapter.GetID()))
			dbContext.IPAddresses().Update(address)
		}
	}

	reconciliationState := repositories.NewInstanceReconciliationState(instance.GetID(), -1)
	dbContext.InstanceReconciliationStates().Upsert(reconciliationState)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func instanceDetailsOf(ctx context.Context, identifierCache services.IdentifierLookup, details InstanceDetails) (repositories.InstanceDetails, error) {
	switch details := details.(type) {
	case VMDetails:
		return repositories.NewVMDetails(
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

		return repositories.NewMicroVMDetails(
			kernelImageID,
			details.CloudInit.Meta,
			details.CloudInit.Vendor,
			details.CloudInit.User,
			details.CloudInit.Network,
		), nil

	case ContainerDetails:
		return repositories.NewContainerDetails(details.Process), nil

	default:
		return nil, fmt.Errorf("unsupported instance details type: %T", details)
	}
}

type InspectInstanceNetwork struct {
	Network   *repositories.Network
	Adapter   *repositories.NetworkAdapter
	Addresses []string
}

type InspectInstanceCommand struct {
	Identifier string
}

type InspectInstanceResult struct {
	Instance *repositories.Instance
	Image    string
	Kernel   string
	Networks []InspectInstanceNetwork
}

func handleInspectInstance(ctx context.Context, command InspectInstanceCommand) (InspectInstanceResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return InspectInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := findInstance(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return InspectInstanceResult{}, err
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instance.GetID()))

	instanceNetworks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithIDs(instance.GetNetworkOrder()))
	if err != nil {
		return InspectInstanceResult{}, fmt.Errorf("getting networks: %w", err)
	}

	networkAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instance.GetID()))
	if err != nil {
		return InspectInstanceResult{}, fmt.Errorf("getting network adapters: %w", err)
	}

	networks := make([]InspectInstanceNetwork, 0, len(instanceNetworks))

	for _, instanceNetwork := range instanceNetworks {
		var networkAdapter *repositories.NetworkAdapter

		for _, adapter := range networkAdapters {
			if adapter.GetNetworkID() == instanceNetwork.GetID() {
				networkAdapter = adapter
				break
			}
		}

		if networkAdapter == nil {
			return InspectInstanceResult{}, fmt.Errorf("network adapter not found for network %s", instanceNetwork.GetID().String())
		}

		ipAddresses, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().WithNetworkAdapterID(networkAdapter.GetID()))
		if err != nil {
			return InspectInstanceResult{}, fmt.Errorf("getting addresses of network adapter %s: %w", networkAdapter.GetID(), err)
		}

		addresses := make([]string, 0, len(ipAddresses))
		for _, ipAddress := range ipAddresses {
			addresses = append(addresses, ipAddress.GetAddress())
		}

		networks = append(networks, InspectInstanceNetwork{
			Network:   instanceNetwork,
			Adapter:   networkAdapter,
			Addresses: addresses,
		})
	}

	image, err := imageIdentifier(ctx, dbContext, instance.GetImageID())
	if err != nil {
		return InspectInstanceResult{}, err
	}

	kernel := ""

	microVMDetails, isMicroVM := instance.GetDetails().(*repositories.MicroVMDetails)
	if isMicroVM {
		kernel, err = imageIdentifier(ctx, dbContext, &microVMDetails.KernelImageID)
		if err != nil {
			return InspectInstanceResult{}, err
		}
	}

	return InspectInstanceResult{
		Instance: instance,
		Image:    image,
		Kernel:   kernel,
		Networks: networks,
	}, nil
}

func imageIdentifier(ctx context.Context, dbContext db.Context, imageID *uuid.UUID) (string, error) {
	if imageID == nil {
		return "", nil
	}

	image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithID(*imageID))
	if err != nil {
		return "", fmt.Errorf("getting image %s: %w", imageID, err)
	}

	if image.GetName() != nil {
		return *image.GetName(), nil
	}

	return image.GetSha256(), nil
}

type GetInstanceStatusCommand struct {
	Identifier string
}

type GetInstanceStatusResult struct {
	Instance *repositories.Instance
}

func handleGetInstanceStatus(ctx context.Context, command GetInstanceStatusCommand) (GetInstanceStatusResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return GetInstanceStatusResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := findInstance(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return GetInstanceStatusResult{}, err
	}

	return GetInstanceStatusResult{Instance: instance}, nil
}

type StartInstanceCommand struct {
	Identifier string
}

type StartInstanceResult struct{}

func handleStartInstance(ctx context.Context, command StartInstanceCommand) (StartInstanceResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return StartInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := findInstance(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return StartInstanceResult{}, err
	}

	instanceID := instance.GetID()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	volumeInfos, err := buildVMVolumeInfos(ctx, dbContext, instanceID)
	if err != nil {
		return StartInstanceResult{}, fmt.Errorf("building volume infos: %w", err)
	}

	instance.SetDesiredState(repositories.InstanceStateRunning)
	dbContext.Instances().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return StartInstanceResult{}, fmt.Errorf("saving changes: %w", err)
	}

	node, err := findNode(ctx, dbContext, instance.GetNodeID())
	if err != nil {
		return StartInstanceResult{}, err
	}

	conn, err := agentConnection(scope, node)
	if err != nil {
		return StartInstanceResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case repositories.InstanceKindVM:
		agentClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.StartVM(ctx, connect.NewRequest(&agent.StartVMRequest{
			VmId:    instanceID.String(),
			Volumes: volumeInfos,
		}))

	case repositories.InstanceKindMicroVM:
		agentClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.StartMicroVM(ctx, connect.NewRequest(&agent.StartMicroVMRequest{
			MicroVmId: instanceID.String(),
			Volumes:   volumeInfos,
		}))

	case repositories.InstanceKindContainer:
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
		case repositories.PoolDriverLocal:
			volumeInfo.Driver = &types.VmVolumeInfo_Local{Local: &types.LocalVolumeDriver{}}

		case repositories.PoolDriverCeph:
			return nil, connect.NewError(connect.CodeUnimplemented, errors.New("the ceph volume driver is not implemented yet"))

		default:
			return nil, fmt.Errorf("unknown pool driver: %s", pool.GetDriver())
		}

		volumeInfos = append(volumeInfos, volumeInfo)
	}

	return volumeInfos, nil
}

func volumeContentProtoOf(content repositories.VolumeContent) (types.VolumeContent, error) {
	switch content {
	case repositories.VolumeContentBlock:
		return types.VolumeContent_VOLUME_CONTENT_BLOCK, nil

	case repositories.VolumeContentFilesystem:
		return types.VolumeContent_VOLUME_CONTENT_FILESYSTEM, nil

	default:
		return 0, fmt.Errorf("unknown volume content: %s", content)
	}
}

type RestartInstanceCommand struct {
	Identifier string
}

type RestartInstanceResult struct{}

func handleRestartInstance(ctx context.Context, command RestartInstanceCommand) (RestartInstanceResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return RestartInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := findInstance(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return RestartInstanceResult{}, err
	}

	instanceID := instance.GetID()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	node, err := findNode(ctx, dbContext, instance.GetNodeID())
	if err != nil {
		return RestartInstanceResult{}, err
	}

	conn, err := agentConnection(scope, node)
	if err != nil {
		return RestartInstanceResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case repositories.InstanceKindVM:
		agentClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.RestartVM(ctx, connect.NewRequest(&agent.RestartVMRequest{
			VmId: instanceID.String(),
		}))

	case repositories.InstanceKindMicroVM:
		agentClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.RestartMicroVM(ctx, connect.NewRequest(&agent.RestartMicroVMRequest{
			MicroVmId: instanceID.String(),
		}))

	case repositories.InstanceKindContainer:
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

func handleStopInstance(ctx context.Context, command StopInstanceCommand) (StopInstanceResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return StopInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := findInstance(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return StopInstanceResult{}, err
	}

	instanceID := instance.GetID()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	instance.SetDesiredState(repositories.InstanceStateStopped)
	dbContext.Instances().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return StopInstanceResult{}, fmt.Errorf("saving changes: %w", err)
	}

	node, err := findNode(ctx, dbContext, instance.GetNodeID())
	if err != nil {
		return StopInstanceResult{}, err
	}

	conn, err := agentConnection(scope, node)
	if err != nil {
		return StopInstanceResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case repositories.InstanceKindVM:
		agentClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.StopVM(ctx, connect.NewRequest(&agent.StopVMRequest{
			VmId: instanceID.String(),
		}))

	case repositories.InstanceKindMicroVM:
		agentClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		_, err = agentClient.StopMicroVM(ctx, connect.NewRequest(&agent.StopMicroVMRequest{
			MicroVmId: instanceID.String(),
		}))

	case repositories.InstanceKindContainer:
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

type ListInstancesCommand struct{}

type ListInstancesResult struct {
	Instances []*repositories.Instance
}

func handleListInstances(ctx context.Context, _ ListInstancesCommand) (ListInstancesResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return ListInstancesResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instances, err := dbContext.Instances().List(ctx, repositories.NewInstanceFilter())
	if err != nil {
		return ListInstancesResult{}, fmt.Errorf("getting instances: %w", err)
	}

	return ListInstancesResult{Instances: instances}, nil
}

type DeleteInstanceCommand struct {
	Identifier string
	Force      bool
}

type DeleteInstanceResult struct{}

func handleDeleteInstance(ctx context.Context, command DeleteInstanceCommand) (DeleteInstanceResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return DeleteInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := findInstance(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return DeleteInstanceResult{}, err
	}

	instanceID := instance.GetID()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	node, err := findNode(ctx, dbContext, instance.GetNodeID())
	if err != nil {
		return DeleteInstanceResult{}, err
	}

	conn, err := agentConnection(scope, node)
	if err != nil {
		return DeleteInstanceResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case repositories.InstanceKindVM:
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

	case repositories.InstanceKindMicroVM:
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

	case repositories.InstanceKindContainer:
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

func handleOpenSerialConsole(ctx context.Context, command OpenSerialConsoleCommand) (OpenSerialConsoleResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return OpenSerialConsoleResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := findInstance(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return OpenSerialConsoleResult{}, err
	}

	instanceID := instance.GetID()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	node, err := findNode(ctx, dbContext, instance.GetNodeID())
	if err != nil {
		return OpenSerialConsoleResult{}, err
	}

	conn, err := agentConnection(scope, node)
	if err != nil {
		return OpenSerialConsoleResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	var port int32

	switch instance.GetKind() {
	case repositories.InstanceKindVM:
		vmClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		agentResponse, err := vmClient.OpenSerialConsole(ctx, connect.NewRequest(&agent.OpenVmSerialConsoleRequest{
			InstanceId: instanceID.String(),
		}))
		if err != nil {
			return OpenSerialConsoleResult{}, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.Msg.GetPort()

	case repositories.InstanceKindMicroVM:
		microVMClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		agentResponse, err := microVMClient.OpenSerialConsole(ctx, connect.NewRequest(&agent.OpenMicrovmSerialConsoleRequest{
			InstanceId: instanceID.String(),
		}))
		if err != nil {
			return OpenSerialConsoleResult{}, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.Msg.GetPort()

	case repositories.InstanceKindContainer:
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

func findInstance(ctx context.Context, scope *ioc.DependencyProvider, dbContext db.Context, identifier string) (*repositories.Instance, error) {
	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return nil, fmt.Errorf("instance not found: %w", err)
	}

	return instance, nil
}

func findNode(ctx context.Context, dbContext db.Context, nodeID uuid.UUID) (*repositories.Node, error) {
	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(nodeID))
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	return node, nil
}

func agentConnection(scope *ioc.DependencyProvider, node *repositories.Node) (*network.ConnectConn, error) {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
	}

	return conn, nil
}
