package northbound

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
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

type InstanceServiceServer struct {
	northboundconnect.UnimplementedInstanceServiceHandler
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) DeleteInstance(ctx context.Context, req *connect.Request[northbound.DeleteInstanceRequest]) (*connect.Response[northbound.DeleteInstanceResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, req.Msg.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	instanceFilter := repositories.NewInstanceFilter().WithID(instanceID)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().WithID(instance.GetNodeID())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case repositories.InstanceKindVM:
		agentClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		if req.Msg.GetForce() {
			_, err = agentClient.StopVM(ctx, connect.NewRequest(&agent.StopVMRequest{
				VmId: instanceID.String(),
			}))
			if err != nil {
				return nil, fmt.Errorf("calling agent to stop vm: %w", err)
			}
		}

		_, err = agentClient.DeleteVM(ctx, connect.NewRequest(&agent.DeleteVMRequest{
			VmId: instanceID.String(),
		}))
		if err != nil {
			return nil, fmt.Errorf("calling agent to delete vm: %w", err)
		}

	case repositories.InstanceKindMicroVM:
		agentClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		if req.Msg.GetForce() {
			_, err = agentClient.StopMicroVM(ctx, connect.NewRequest(&agent.StopMicroVMRequest{
				MicroVmId: instanceID.String(),
			}))
			if err != nil {
				return nil, fmt.Errorf("calling agent to stop microvm: %w", err)
			}
		}

		_, err = agentClient.DeleteMicroVM(ctx, connect.NewRequest(&agent.DeleteMicroVMRequest{
			MicroVmId: instanceID.String(),
		}))
		if err != nil {
			return nil, fmt.Errorf("calling agent to delete microvm: %w", err)
		}

	case repositories.InstanceKindContainer:
		agentClient := managementconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		if req.Msg.GetForce() {
			_, err = agentClient.StopContainer(ctx, connect.NewRequest(&agent.StopContainerRequest{
				ContainerId: instanceID.String(),
			}))
			if err != nil {
				return nil, fmt.Errorf("calling agent to stop container: %w", err)
			}
		}

		_, err = agentClient.DeleteContainer(ctx, connect.NewRequest(&agent.DeleteContainerRequest{
			ContainerId: instanceID.String(),
		}))
		if err != nil {
			return nil, fmt.Errorf("calling agent to delete container: %w", err)
		}

	default:
		return nil, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	networkAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instanceID))
	if err != nil {
		return nil, fmt.Errorf("listing network adapters: %w", err)
	}

	for _, networkAdapter := range networkAdapters {
		dbContext.NetworkAdapters().Delete(networkAdapter)
	}

	node.SetCPUCountReserved(node.GetCPUCountReserved() - instance.GetCPUCount())
	node.SetRAMBytesReserved(node.GetRAMBytesReserved() - instance.GetRAMBytes())
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() - instance.GetDiskBytes())
	dbContext.Nodes().Update(node)

	dbContext.Instances().Delete(instance)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return connect.NewResponse(&northbound.DeleteInstanceResponse{}), nil
}

func (s *InstanceServiceServer) CreateInstance(ctx context.Context, req *connect.Request[northbound.CreateInstanceRequest]) (*connect.Response[northbound.CreateInstanceResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	pins, err := networkNodePins(ctx, scope, dbContext, req.Msg)
	if err != nil {
		return nil, err
	}

	pinnedNode, err := resolveNodePin(pins)
	if err != nil {
		return nil, err
	}

	schedulingFilter := repositories.SchedulingFilter{
		Arch:            req.Msg.GetArch(),
		NodePool:        req.Msg.GetSchedulingInfo().GetNodePool(),
		SchedulingGroup: req.Msg.GetSchedulingInfo().GetGroup(),
		CPUCount:        req.Msg.GetMachineSpec().GetCpuCores(),
		RAMBytes:        req.Msg.GetMachineSpec().GetRamBytes(),
		DiskBytes:       req.Msg.GetMachineSpec().GetDiskBytes(),
		NodeID:          pinnedNode,
	}

	node, err := dbContext.Nodes().FindNodeForScheduling(ctx, schedulingFilter)
	if errors.Is(err, repositories.ErrNodeNotFound) {
		return nil, repositories.ErrInsufficientCapacity
	} else if err != nil {
		return nil, fmt.Errorf("finding node for scheduling: %w", err)
	}

	id, err := s.createReservation(ctx, scope, req.Msg, node)
	if err != nil {
		return nil, fmt.Errorf("creating reservation: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", id))

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(id))
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetReservationStatus(repositories.ReservationStatusConfirmed)
	dbContext.Instances().Update(instance)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.CreateInstance(ctx, instance.GetID())

	return connect.NewResponse(&northbound.CreateInstanceResponse{
		Id: instance.GetID().String(),
	}), nil
}

func (s *InstanceServiceServer) ModifyInstance(_ context.Context, _ *connect.Request[northbound.ModifyInstanceRequest]) (*connect.Response[northbound.ModifyInstanceResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("modifying an instance is not supported yet"))
}

type nodePin struct {
	nodeID uuid.UUID
	source string
}

func networkNodePins(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	dbContext db.Context,
	req *northbound.CreateInstanceRequest,
) ([]nodePin, error) {
	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	var pins []nodePin

	for _, networkInfo := range req.GetNetworks() {
		networkIdentifier := networkInfo.GetId()
		if networkIdentifier == "" {
			networkIdentifier = networkInfo.GetName()
		}

		networkID, err := identifierCache.NetworkID(ctx, networkIdentifier)
		if err != nil {
			return nil, fmt.Errorf("getting network id: %w", err)
		}

		network, err := dbContext.Networks().Find(ctx, networkID)
		if err != nil {
			return nil, fmt.Errorf("getting network %q: %w", networkIdentifier, err)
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

func (s *InstanceServiceServer) createReservation(ctx context.Context, scope *ioc.DependencyProvider, req *northbound.CreateInstanceRequest, node *repositories.Node) (uuid.UUID, error) {
	innerScope := scope.NewScope()
	defer logging.CloseAndLog(ctx, innerScope, "dependency scope")

	dbFactory := ioc.GetDependency[db.Factory](innerScope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](innerScope)

	imageID, err := identifierCache.ImageID(ctx, req.GetImage())
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("looking up image id: %w", err)
	}

	networkIDs := make([]uuid.UUID, 0, len(req.GetNetworks()))
	for _, networkInfo := range req.GetNetworks() {
		networkIdentifier := networkInfo.GetId()
		if networkIdentifier == "" {
			networkIdentifier = networkInfo.GetName()
		}

		networkID, err := identifierCache.NetworkID(ctx, networkIdentifier)
		if err != nil {
			return uuid.UUID{}, fmt.Errorf("getting network id: %w", err)
		}

		networkIDs = append(networkIDs, networkID)
	}

	networks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithIDs(networkIDs))
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("getting networks: %w", err)
	}

	if len(networks) != len(networkIDs) {
		return uuid.UUID{}, fmt.Errorf("not all networks exist")
	}

	node.SetCPUCountReserved(node.GetCPUCountReserved() + req.GetMachineSpec().GetCpuCores())
	node.SetRAMBytesReserved(node.GetRAMBytesReserved() + req.GetMachineSpec().GetRamBytes())
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() + req.GetMachineSpec().GetDiskBytes())

	dbContext.Nodes().Update(node)

	id, name, err := ParseIDAndName(req.Id, req.Name)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("parsing id and name: %w", err)
	}

	var details repositories.InstanceDetails

	switch d := req.GetDetails().(type) {
	case *northbound.CreateInstanceRequest_VmDetails:
		details = repositories.NewVMDetails(
			d.VmDetails.GetCloudInit().GetMeta(),
			d.VmDetails.GetCloudInit().GetVendor(),
			d.VmDetails.GetCloudInit().GetUser(),
			d.VmDetails.GetCloudInit().GetNetwork(),
		)

	case *northbound.CreateInstanceRequest_MicroVmDetails:
		kernelImageID, err := identifierCache.ImageID(ctx, d.MicroVmDetails.Kernel)
		if err != nil {
			return uuid.UUID{}, fmt.Errorf("looking up kernel image id: %w", err)
		}

		details = repositories.NewMicoVMDetails(
			kernelImageID,
			d.MicroVmDetails.GetCloudInit().GetMeta(),
			d.MicroVmDetails.GetCloudInit().GetVendor(),
			d.MicroVmDetails.GetCloudInit().GetUser(),
			d.MicroVmDetails.GetCloudInit().GetNetwork(),
		)

	case *northbound.CreateInstanceRequest_ContainerDetails:
		var terminal *bool
		if d.ContainerDetails.GetProcess().GetTerminal() != nil {
			terminal = &d.ContainerDetails.Process.Terminal.Value
		}

		var noNewPrivileges *bool
		if d.ContainerDetails.GetProcess().GetNoNewPrivileges() != nil {
			noNewPrivileges = &d.ContainerDetails.Process.NoNewPrivileges.Value
		}

		var process *repositories.ContainerDetailsProcess
		if d.ContainerDetails.GetProcess() != nil {
			process = &repositories.ContainerDetailsProcess{
				Args:            d.ContainerDetails.GetProcess().GetArgs(),
				Cwd:             d.ContainerDetails.GetProcess().GetCwd(),
				Env:             d.ContainerDetails.GetProcess().GetEnv(),
				Terminal:        terminal,
				NoNewPrivileges: noNewPrivileges,
			}
		}

		details = repositories.NewContainerDetails(
			process,
		)

	default:
		return uuid.UUID{}, fmt.Errorf("unsupported instance details type: %T", req.GetDetails())
	}

	desiredState := repositories.InstanceStateStopped
	if req.GetStartImmediately() {
		desiredState = repositories.InstanceStateRunning
	}

	instance := repositories.NewInstance(
		id,
		name,
		desiredState,
		node.GetID(),
		imageID,
		req.GetSchedulingInfo().GetNodePool(),
		req.GetArch(),
		req.GetSchedulingInfo().GetGroup(),
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetReadonlyDisk(),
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
			return uuid.UUID{}, fmt.Errorf("network %s not found", networkID)
		}

		addresses, err := services.ReserveIPAddresses(ctx, scope, network, req.GetNetworks()[i].GetAddresses())
		if err != nil {
			return uuid.UUID{}, fmt.Errorf("reserving addresses on network %s: %w", network.GetName(), err)
		}

		networkAdapter := repositories.NewNetworkAdapter(
			instance.GetID(),
			networkID,
			req.GetNetworks()[i].GetMacAddress(),
			req.GetNetworks()[i].GetAliases(),
		)
		dbContext.NetworkAdapters().Insert(networkAdapter)

		for _, address := range addresses {
			address.SetNetworkAdapterID(pointer.To(networkAdapter.GetID()))
			dbContext.IPAddresses().Update(address)
		}
	}

	// seeded below the instance's initial version (0) so a never-yet-reconciled
	// instance is immediately visible to ListMissedReconciliations
	reconciliationState := repositories.NewInstanceReconciliationState(instance.GetID(), -1)
	dbContext.InstanceReconciliationStates().Upsert(reconciliationState)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("saving changes: %w", err)
	}

	return id, nil
}

func (s *InstanceServiceServer) ListInstances(ctx context.Context, _ *connect.Request[northbound.ListInstanceRequest], stream *connect.ServerStream[northbound.ListInstanceResponse]) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instances, err := dbContext.Instances().List(ctx, repositories.NewInstanceFilter())
	if err != nil {
		return fmt.Errorf("getting instances: %w", err)
	}

	for _, instance := range instances {
		err = stream.Send(&northbound.ListInstanceResponse{
			InstanceId: instance.GetID().String(),
			Name:       instance.GetName(),
			Kind:       string(instance.GetKind()),
		})
		if err != nil {
			return fmt.Errorf("sending instance: %w", err)
		}
	}

	return nil
}

func (s *InstanceServiceServer) OpenSerialConsole(ctx context.Context, req *connect.Request[northbound.OpenSerialConsoleRequest]) (*connect.Response[northbound.OpenSerialConsoleResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, req.Msg.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	instanceFilter := repositories.NewInstanceFilter().WithID(instanceID)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().WithID(instance.GetNodeID())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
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
			return nil, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.Msg.GetPort()

	case repositories.InstanceKindMicroVM:
		microVMClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		agentResponse, err := microVMClient.OpenSerialConsole(ctx, connect.NewRequest(&agent.OpenMicrovmSerialConsoleRequest{
			InstanceId: instanceID.String(),
		}))
		if err != nil {
			return nil, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.Msg.GetPort()

	case repositories.InstanceKindContainer:
		containerClient := managementconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		agentResponse, err := containerClient.OpenSerialConsole(ctx, connect.NewRequest(&agent.OpenContainerConsoleRequest{
			InstanceId: instanceID.String(),
		}))
		if err != nil {
			return nil, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.Msg.GetPort()

	default:
		return nil, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	return connect.NewResponse(&northbound.OpenSerialConsoleResponse{
		Host: node.GetAddress(),
		Port: port,
	}), nil
}

func (s *InstanceServiceServer) StopInstance(ctx context.Context, req *connect.Request[northbound.StopInstanceRequest]) (*connect.Response[northbound.StopInstanceResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, req.Msg.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	instanceFilter := repositories.NewInstanceFilter().WithID(instanceID)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetDesiredState(repositories.InstanceStateStopped)
	dbContext.Instances().Update(instance)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().WithID(instance.GetNodeID())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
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
		return nil, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	if err != nil {
		return nil, fmt.Errorf("calling agent to stop instance: %w", err)
	}

	return connect.NewResponse(&northbound.StopInstanceResponse{}), nil
}

func (s *InstanceServiceServer) StartInstance(ctx context.Context, req *connect.Request[northbound.StartInstanceRequest]) (*connect.Response[northbound.StartInstanceResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, req.Msg.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	instanceFilter := repositories.NewInstanceFilter().WithID(instanceID)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	volumeInfos, err := buildVMVolumeInfos(ctx, dbContext, instanceID)
	if err != nil {
		return nil, fmt.Errorf("building volume infos: %w", err)
	}

	instance.SetDesiredState(repositories.InstanceStateRunning)
	dbContext.Instances().Update(instance)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().WithID(instance.GetNodeID())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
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
		return nil, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	if err != nil {
		return nil, fmt.Errorf("calling agent to start instance: %w", err)
	}

	return connect.NewResponse(&northbound.StartInstanceResponse{}), nil
}

func (s *InstanceServiceServer) RestartInstance(ctx context.Context, req *connect.Request[northbound.RestartInstanceRequest]) (*connect.Response[northbound.RestartInstanceResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, req.Msg.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	instanceFilter := repositories.NewInstanceFilter().WithID(instanceID)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().WithID(instance.GetNodeID())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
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
		return nil, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	if err != nil {
		return nil, fmt.Errorf("calling agent to restart instance: %w", err)
	}

	return connect.NewResponse(&northbound.RestartInstanceResponse{}), nil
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

func (s *InstanceServiceServer) InspectInstance(ctx context.Context, req *connect.Request[northbound.InspectInstanceRequest]) (*connect.Response[northbound.InspectInstanceResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, req.Msg.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	instanceFilter := repositories.NewInstanceFilter().WithID(instanceID)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instanceNetworks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithIDs(instance.GetNetworkOrder()))
	if err != nil {
		return nil, fmt.Errorf("getting networks: %w", err)
	}

	networkAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instanceID))
	if err != nil {
		return nil, fmt.Errorf("getting network adapters: %w", err)
	}

	var networkInfos []*northbound.NetworkInfo

	for _, instanceNetwork := range instanceNetworks {
		var networkAdapter *repositories.NetworkAdapter

		for _, adapter := range networkAdapters {
			if adapter.GetNetworkID().String() == instanceNetwork.GetID().String() {
				networkAdapter = adapter
				break
			}
		}

		if networkAdapter == nil {
			return nil, fmt.Errorf("network adapter not found for network %s", instanceNetwork.GetID().String())
		}

		ipAddresses, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().WithNetworkAdapterID(networkAdapter.GetID()))
		if err != nil {
			return nil, fmt.Errorf("getting addresses of network adapter %s: %w", networkAdapter.GetID(), err)
		}

		addresses := make([]string, 0, len(ipAddresses))
		for _, ipAddress := range ipAddresses {
			addresses = append(addresses, ipAddress.GetAddress())
		}

		networkInfos = append(networkInfos, &northbound.NetworkInfo{
			Id:         instanceNetwork.GetID().String(),
			Name:       instanceNetwork.GetName(),
			MacAddress: networkAdapter.GetMacAddress(),
			Addresses:  addresses,
			Aliases:    networkAdapter.GetAliases(),
		})
	}

	image, err := imageIdentifier(ctx, dbContext, instance.GetImageID())
	if err != nil {
		return nil, err
	}

	instanceStatus, err := mapInstanceState(instance.GetCurrentState())
	if err != nil {
		return nil, err
	}

	reservationStatus, err := mapReservationStatus(instance.GetReservationStatus())
	if err != nil {
		return nil, err
	}

	desiredStatus, err := mapDesiredState(instance.GetDesiredState())
	if err != nil {
		return nil, err
	}

	response := &northbound.InspectInstanceResponse{
		Id:    instance.GetID().String(),
		Arch:  instance.GetArch(),
		Image: image,
		MachineSpec: &types.MachineSpec{
			CpuCores:  instance.GetCPUCount(),
			RamBytes:  instance.GetRAMBytes(),
			DiskBytes: instance.GetDiskBytes(),
		},
		ReadonlyDisk: instance.GetReadonlyDisk(),
		SchedulingInfo: &types.SchedulingInfo{
			Group:    instance.GetSchedulingGroup(),
			NodePool: instance.GetNodePool(),
		},
		Networks:          networkInfos,
		Name:              instance.GetName(),
		Status:            instanceStatus,
		ReservationStatus: reservationStatus,
		ReservationError:  instance.GetReservationError(),
		DesiredStatus:     desiredStatus,
	}

	switch d := instance.GetDetails().(type) {
	case *repositories.VMDetails:
		response.Details = &northbound.InspectInstanceResponse_VmDetails{
			VmDetails: &northbound.VmDetails{
				CloudInit: &types.CloudInitData{
					Vendor:  d.CloudInitVendorData,
					Meta:    d.CloudInitMetaData,
					User:    d.CloudInitUserData,
					Network: d.CloudInitNetworkConfig,
				},
			},
		}

	case *repositories.MicoVMDetails:
		kernel, err := imageIdentifier(ctx, dbContext, &d.KernelImageID)
		if err != nil {
			return nil, err
		}

		response.Details = &northbound.InspectInstanceResponse_MicroVmDetails{
			MicroVmDetails: &northbound.MicroVmDetails{
				Kernel: kernel,
				CloudInit: &types.CloudInitData{
					Vendor:  d.CloudInitVendorData,
					Meta:    d.CloudInitMetaData,
					User:    d.CloudInitUserData,
					Network: d.CloudInitNetworkConfig,
				},
			},
		}

	case *repositories.ContainerDetails:
		var process *types.ContainerProcess

		if d.Process != nil {
			var terminal *types.NullableBool
			if d.Process.Terminal != nil {
				terminal = &types.NullableBool{Value: *d.Process.Terminal}
			}

			var noNewPrivileges *types.NullableBool
			if d.Process.NoNewPrivileges != nil {
				noNewPrivileges = &types.NullableBool{Value: *d.Process.NoNewPrivileges}
			}

			process = &types.ContainerProcess{
				Args:            d.Process.Args,
				Cwd:             d.Process.Cwd,
				Env:             d.Process.Env,
				Terminal:        terminal,
				NoNewPrivileges: noNewPrivileges,
			}
		}

		response.Details = &northbound.InspectInstanceResponse_ContainerDetails{
			ContainerDetails: &northbound.ContainerDetails{
				Process: process,
			},
		}

	default:
		return nil, fmt.Errorf("unsupported instance details type: %T", d)
	}

	return connect.NewResponse(response), nil
}

func mapReservationStatus(status repositories.ReservationStatus) (northbound.ReservationStatus, error) {
	switch status {
	case repositories.ReservationStatusPending:
		return northbound.ReservationStatus_RESERVATION_STATUS_PENDING, nil
	case repositories.ReservationStatusConfirmed:
		return northbound.ReservationStatus_RESERVATION_STATUS_CONFIRMED, nil
	case repositories.ReservationStatusDispatched:
		return northbound.ReservationStatus_RESERVATION_STATUS_DISPATCHED, nil
	case repositories.ReservationStatusPlaced:
		return northbound.ReservationStatus_RESERVATION_STATUS_PLACED, nil
	case repositories.ReservationStatusFailed:
		return northbound.ReservationStatus_RESERVATION_STATUS_FAILED, nil
	default:
		return 0, fmt.Errorf("unknown reservation status: %s", status)
	}
}

func mapInstanceState(state repositories.InstanceState) (types.InstanceStatus, error) {
	switch state {
	case repositories.InstanceStateUnknown:
		return types.InstanceStatus_INSTANCE_STATUS_CREATING, nil
	case repositories.InstanceStateRunning:
		return types.InstanceStatus_INSTANCE_STATUS_RUNNING, nil
	case repositories.InstanceStateStopped:
		return types.InstanceStatus_INSTANCE_STATUS_STOPPED, nil
	default:
		return 0, fmt.Errorf("unknown instance state: %s", state)
	}
}

func mapDesiredState(state repositories.InstanceState) (types.InstanceStatus, error) {
	switch state {
	case repositories.InstanceStateRunning:
		return types.InstanceStatus_INSTANCE_STATUS_RUNNING, nil
	case repositories.InstanceStateStopped:
		return types.InstanceStatus_INSTANCE_STATUS_STOPPED, nil
	default:
		return 0, fmt.Errorf("unknown desired instance state: %s", state)
	}
}

func (s *InstanceServiceServer) GetStatus(ctx context.Context, req *connect.Request[northbound.GetStatusRequest]) (*connect.Response[northbound.GetStatusResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, req.Msg.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID))

	instanceFilter := repositories.NewInstanceFilter().WithID(instanceID)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instanceStatus, err := mapInstanceState(instance.GetCurrentState())
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.GetStatusResponse{
		Status: instanceStatus,
	}), nil
}
