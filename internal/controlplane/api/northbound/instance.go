package northbound

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type InstanceServiceServer struct {
	northbound.UnimplementedInstanceServiceServer
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) DeleteInstance(ctx context.Context, req *northbound.DeleteInstanceRequest) (*northbound.DeleteInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceId, err := identifierCache.InstanceId(ctx, req.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	instanceFilter := repositories.NewInstanceFilter().WithId(instanceId)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().WithId(instance.GetNodeId())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	switch instance.GetKind() {
	case repositories.InstanceKindVm:
		agentClient := agent.NewVmServiceClient(conn)

		if req.GetForce() {
			_, err = agentClient.StopVm(ctx, &agent.StopVmRequest{
				VmId: instanceId.String(),
			})
			if err != nil {
				return nil, fmt.Errorf("calling agent to stop vm: %w", err)
			}
		}

		_, err = agentClient.DeleteVm(ctx, &agent.DeleteVmRequest{
			VmId: instanceId.String(),
		})
		if err != nil {
			return nil, fmt.Errorf("calling agent to delete vm: %w", err)
		}

	case repositories.InstanceKindMicroVM:
		agentClient := agent.NewMicroVmServiceClient(conn)

		if req.GetForce() {
			_, err = agentClient.StopMicroVm(ctx, &agent.StopMicroVmRequest{
				MicroVmId: instanceId.String(),
			})
			if err != nil {
				return nil, fmt.Errorf("calling agent to stop microvm: %w", err)
			}
		}

		_, err = agentClient.DeleteMicroVm(ctx, &agent.DeleteMicroVmRequest{
			MicroVmId: instanceId.String(),
		})
		if err != nil {
			return nil, fmt.Errorf("calling agent to delete microvm: %w", err)
		}

	case repositories.InstanceKindContainer:
		agentClient := agent.NewContainerServiceClient(conn)

		if req.GetForce() {
			_, err = agentClient.StopContainer(ctx, &agent.StopContainerRequest{
				ContainerId: instanceId.String(),
			})
			if err != nil {
				return nil, fmt.Errorf("calling agent to stop container: %w", err)
			}
		}

		_, err = agentClient.DeleteContainer(ctx, &agent.DeleteContainerRequest{
			ContainerId: instanceId.String(),
		})
		if err != nil {
			return nil, fmt.Errorf("calling agent to delete container: %w", err)
		}

	default:
		return nil, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	networkAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceId(instanceId))
	if err != nil {
		return nil, fmt.Errorf("listing network adapters: %w", err)
	}

	for _, networkAdapter := range networkAdapters {
		dbContext.NetworkAdapters().Delete(networkAdapter)
	}

	node.SetCpuCountReserved(node.GetCpuCountReserved() - instance.GetCpuCount())
	node.SetRamBytesReserved(node.GetRamBytesReserved() - instance.GetRamBytes())
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() - instance.GetDiskBytes())
	dbContext.Nodes().Update(node)

	dbContext.Instances().Delete(instance)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &northbound.DeleteInstanceResponse{}, nil
}

func (s *InstanceServiceServer) CreateInstance(ctx context.Context, req *northbound.CreateInstanceRequest) (*northbound.CreateInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	pins, err := networkNodePins(ctx, scope, dbContext, req)
	if err != nil {
		return nil, err
	}

	pinnedNode, err := resolveNodePin(pins)
	if err != nil {
		return nil, err
	}

	schedulingFilter := repositories.SchedulingFilter{
		Arch:            req.GetArch(),
		NodePool:        req.GetSchedulingInfo().GetNodePool(),
		SchedulingGroup: req.GetSchedulingInfo().GetGroup(),
		CpuCount:        req.GetMachineSpec().GetCpuCores(),
		RamBytes:        req.GetMachineSpec().GetRamBytes(),
		DiskBytes:       req.GetMachineSpec().GetDiskBytes(),
		NodeId:          pinnedNode,
	}

	node, err := dbContext.Nodes().FindNodeForScheduling(ctx, schedulingFilter)
	if errors.Is(err, repositories.ErrNodeNotFound) {
		return nil, repositories.ErrInsufficientCapacity
	} else if err != nil {
		return nil, fmt.Errorf("finding node for scheduling: %w", err)
	}

	id, err := s.createReservation(ctx, scope, req, node)
	if err != nil {
		return nil, fmt.Errorf("creating reservation: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", id))

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(id))
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetReservationStatus(repositories.ReservationStatusConfirmed)
	dbContext.Instances().Update(instance)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.CreateInstance(instance.GetId())

	return &northbound.CreateInstanceResponse{
		Id: instance.GetId().String(),
	}, nil
}

func (s *InstanceServiceServer) ModifyInstance(ctx context.Context, req *northbound.ModifyInstanceRequest) (*northbound.ModifyInstanceResponse, error) {
	panic("implement me")
}

type nodePin struct {
	nodeId uuid.UUID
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

		networkId, err := identifierCache.NetworkId(ctx, networkIdentifier)
		if err != nil {
			return nil, fmt.Errorf("getting network id: %w", err)
		}

		network, err := dbContext.Networks().Find(ctx, networkId)
		if err != nil {
			return nil, fmt.Errorf("getting network %q: %w", networkIdentifier, err)
		}

		if network.GetNodeId() == nil {
			continue
		}

		pins = append(pins, nodePin{
			nodeId: *network.GetNodeId(),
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
		if pin.nodeId != first.nodeId {
			return nil, fmt.Errorf("%s and %s are pinned to different nodes, the instance cannot use both", first.source, pin.source)
		}
	}

	return &first.nodeId, nil
}

func (s *InstanceServiceServer) createReservation(ctx context.Context, scope *ioc.DependencyProvider, req *northbound.CreateInstanceRequest, node *repositories.Node) (uuid.UUID, error) {
	innerScope := scope.NewScope()
	defer utils.IgnoreError(innerScope.Close)

	dbFactory := ioc.GetDependency[db.Factory](innerScope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](innerScope)

	imageId, err := identifierCache.ImageId(ctx, req.GetImage())
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("looking up image id: %w", err)
	}

	networkIds := make([]uuid.UUID, 0, len(req.GetNetworks()))
	for _, networkInfo := range req.GetNetworks() {
		networkIdentifier := networkInfo.GetId()
		if networkIdentifier == "" {
			networkIdentifier = networkInfo.GetName()
		}

		networkId, err := identifierCache.NetworkId(ctx, networkIdentifier)
		if err != nil {
			return uuid.UUID{}, fmt.Errorf("getting network id: %w", err)
		}

		networkIds = append(networkIds, networkId)
	}

	networks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithIds(networkIds))
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("getting networks: %w", err)
	}

	if len(networks) != len(networkIds) {
		return uuid.UUID{}, fmt.Errorf("not all networks exist")
	}

	node.SetCpuCountReserved(node.GetCpuCountReserved() + req.GetMachineSpec().GetCpuCores())
	node.SetRamBytesReserved(node.GetRamBytesReserved() + req.GetMachineSpec().GetRamBytes())
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() + req.GetMachineSpec().GetDiskBytes())

	dbContext.Nodes().Update(node)

	id, name, err := ParseIdAndName(req.Id, req.Name)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("parsing id and name: %w", err)
	}

	var details repositories.InstanceDetails

	switch d := req.GetDetails().(type) {
	case *northbound.CreateInstanceRequest_VmDetails:
		details = repositories.NewVmDetails(
			d.VmDetails.GetCloudInit().GetMeta(),
			d.VmDetails.GetCloudInit().GetVendor(),
			d.VmDetails.GetCloudInit().GetUser(),
			d.VmDetails.GetCloudInit().GetNetwork(),
		)

	case *northbound.CreateInstanceRequest_MicroVmDetails:
		kernelImageId, err := identifierCache.ImageId(ctx, d.MicroVmDetails.Kernel)
		if err != nil {
			return uuid.UUID{}, fmt.Errorf("looking up kernel image id: %w", err)
		}

		details = repositories.NewMicoVmDetails(
			kernelImageId,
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
		node.GetId(),
		imageId,
		req.GetSchedulingInfo().GetNodePool(),
		req.GetArch(),
		req.GetSchedulingInfo().GetGroup(),
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetReadonlyDisk(),
		networkIds,
		details,
		uuid.New().String(),
	)
	dbContext.Instances().Insert(instance)

	networksById := make(map[uuid.UUID]*repositories.Network, len(networks))
	for _, network := range networks {
		networksById[network.GetId()] = network
	}

	for i, networkId := range networkIds {
		network, ok := networksById[networkId]
		if !ok {
			return uuid.UUID{}, fmt.Errorf("network %s not found", networkId)
		}

		addresses, err := reserveIpAddresses(ctx, scope, network, req.GetNetworks()[i].GetAddresses())
		if err != nil {
			return uuid.UUID{}, fmt.Errorf("reserving addresses on network %s: %w", network.GetName(), err)
		}

		networkAdapter := repositories.NewNetworkAdapter(
			instance.GetId(),
			networkId,
			req.GetNetworks()[i].GetMacAddress(),
			req.GetNetworks()[i].GetAliases(),
		)
		dbContext.NetworkAdapters().Insert(networkAdapter)

		for _, address := range addresses {
			address.SetNetworkAdapterId(pointer.To(networkAdapter.GetId()))
			dbContext.IpAddresses().Update(address)
		}
	}

	// seeded below the instance's initial version (0) so a never-yet-reconciled
	// instance is immediately visible to ListMissedReconciliations
	reconciliationState := repositories.NewInstanceReconciliationState(instance.GetId(), -1)
	dbContext.InstanceReconciliationStates().Upsert(reconciliationState)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("saving changes: %w", err)
	}

	return id, nil
}

func (s *InstanceServiceServer) ListInstances(_ *northbound.ListInstanceRequest, stream grpc.ServerStreamingServer[northbound.ListInstanceResponse]) error {
	ctx := stream.Context()
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instances, err := dbContext.Instances().List(stream.Context(), repositories.NewInstanceFilter())
	if err != nil {
		return fmt.Errorf("getting instances: %w", err)
	}

	for _, instance := range instances {
		err = stream.Send(&northbound.ListInstanceResponse{
			InstanceId: instance.GetId().String(),
			Name:       instance.GetName(),
			Kind:       string(instance.GetKind()),
		})
		if err != nil {
			return fmt.Errorf("sending instance: %w", err)
		}
	}

	return nil
}

func (s *InstanceServiceServer) OpenSerialConsole(ctx context.Context, req *northbound.OpenSerialConsoleRequest) (*northbound.OpenSerialConsoleResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceId, err := identifierCache.InstanceId(ctx, req.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	instanceFilter := repositories.NewInstanceFilter().WithId(instanceId)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().WithId(instance.GetNodeId())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	var port int32

	switch instance.GetKind() {
	case repositories.InstanceKindVm:
		vmClient := agent.NewVmServiceClient(conn)

		agentResponse, err := vmClient.OpenSerialConsole(ctx, &agent.OpenVmSerialConsoleRequest{
			InstanceId: instanceId.String(),
		})
		if err != nil {
			return nil, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.GetPort()

	case repositories.InstanceKindMicroVM:
		microVmClient := agent.NewMicroVmServiceClient(conn)

		agentResponse, err := microVmClient.OpenSerialConsole(ctx, &agent.OpenMicrovmSerialConsoleRequest{
			InstanceId: instanceId.String(),
		})
		if err != nil {
			return nil, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.GetPort()

	case repositories.InstanceKindContainer:
		containerClient := agent.NewContainerServiceClient(conn)

		agentResponse, err := containerClient.OpenSerialConsole(ctx, &agent.OpenContainerConsoleRequest{
			InstanceId: instanceId.String(),
		})
		if err != nil {
			return nil, fmt.Errorf("calling agent to open serial terminal: %w", err)
		}

		port = agentResponse.GetPort()

	default:
		return nil, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	return &northbound.OpenSerialConsoleResponse{
		Host: node.GetAddress(),
		Port: port,
	}, nil
}

func (s *InstanceServiceServer) StopInstance(ctx context.Context, req *northbound.StopInstanceRequest) (*northbound.StopInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceId, err := identifierCache.InstanceId(ctx, req.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	instanceFilter := repositories.NewInstanceFilter().WithId(instanceId)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetDesiredState(repositories.InstanceStateStopped)
	dbContext.Instances().Update(instance)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().WithId(instance.GetNodeId())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	switch instance.GetKind() {
	case repositories.InstanceKindVm:
		agentClient := agent.NewVmServiceClient(conn)
		_, err = agentClient.StopVm(ctx, &agent.StopVmRequest{
			VmId: instanceId.String(),
		})

	case repositories.InstanceKindMicroVM:
		agentClient := agent.NewMicroVmServiceClient(conn)
		_, err = agentClient.StopMicroVm(ctx, &agent.StopMicroVmRequest{
			MicroVmId: instanceId.String(),
		})

	case repositories.InstanceKindContainer:
		agentClient := agent.NewContainerServiceClient(conn)
		_, err = agentClient.StopContainer(ctx, &agent.StopContainerRequest{
			ContainerId: instanceId.String(),
		})

	default:
		return nil, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	if err != nil {
		return nil, fmt.Errorf("calling agent to stop instance: %w", err)
	}

	return &northbound.StopInstanceResponse{}, nil
}

func (s *InstanceServiceServer) StartInstance(ctx context.Context, req *northbound.StartInstanceRequest) (*northbound.StartInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceId, err := identifierCache.InstanceId(ctx, req.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	instanceFilter := repositories.NewInstanceFilter().WithId(instanceId)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	volumeInfos, err := buildVmVolumeInfos(ctx, dbContext, instanceId)
	if err != nil {
		return nil, fmt.Errorf("building volume infos: %w", err)
	}

	instance.SetDesiredState(repositories.InstanceStateRunning)
	dbContext.Instances().Update(instance)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().WithId(instance.GetNodeId())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	switch instance.GetKind() {
	case repositories.InstanceKindVm:
		agentClient := agent.NewVmServiceClient(conn)
		_, err = agentClient.StartVm(ctx, &agent.StartVmRequest{
			VmId:    instanceId.String(),
			Volumes: volumeInfos,
		})

	case repositories.InstanceKindMicroVM:
		agentClient := agent.NewMicroVmServiceClient(conn)
		_, err = agentClient.StartMicroVm(ctx, &agent.StartMicroVmRequest{
			MicroVmId: instanceId.String(),
			Volumes:   volumeInfos,
		})

	case repositories.InstanceKindContainer:
		agentClient := agent.NewContainerServiceClient(conn)
		_, err = agentClient.StartContainer(ctx, &agent.StartContainerRequest{
			ContainerId: instanceId.String(),
			Volumes:     volumeInfos,
		})

	default:
		return nil, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	if err != nil {
		return nil, fmt.Errorf("calling agent to start instance: %w", err)
	}

	return &northbound.StartInstanceResponse{}, nil
}

func (s *InstanceServiceServer) RestartInstance(ctx context.Context, req *northbound.RestartInstanceRequest) (*northbound.RestartInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceId, err := identifierCache.InstanceId(ctx, req.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	instanceFilter := repositories.NewInstanceFilter().WithId(instanceId)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().WithId(instance.GetNodeId())

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	switch instance.GetKind() {
	case repositories.InstanceKindVm:
		agentClient := agent.NewVmServiceClient(conn)
		_, err = agentClient.RestartVm(ctx, &agent.RestartVmRequest{
			VmId: instanceId.String(),
		})

	case repositories.InstanceKindMicroVM:
		agentClient := agent.NewMicroVmServiceClient(conn)
		_, err = agentClient.RestartMicroVm(ctx, &agent.RestartMicroVmRequest{
			MicroVmId: instanceId.String(),
		})

	case repositories.InstanceKindContainer:
		agentClient := agent.NewContainerServiceClient(conn)
		_, err = agentClient.RestartContainer(ctx, &agent.RestartContainerRequest{
			ContainerId: instanceId.String(),
		})

	default:
		return nil, fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	if err != nil {
		return nil, fmt.Errorf("calling agent to restart instance: %w", err)
	}

	return &northbound.RestartInstanceResponse{}, nil
}

func imageIdentifier(ctx context.Context, dbContext db.Context, imageId *uuid.UUID) (string, error) {
	if imageId == nil {
		return "", nil
	}

	image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithId(*imageId))
	if err != nil {
		return "", fmt.Errorf("getting image %s: %w", imageId, err)
	}

	if image.GetName() != nil {
		return *image.GetName(), nil
	}

	return image.GetSha256(), nil
}

func (s *InstanceServiceServer) InspectInstance(ctx context.Context, req *northbound.InspectInstanceRequest) (*northbound.InspectInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceId, err := identifierCache.InstanceId(ctx, req.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	instanceFilter := repositories.NewInstanceFilter().WithId(instanceId)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instanceNetworks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithIds(instance.GetNetworkOrder()))
	if err != nil {
		return nil, fmt.Errorf("getting networks: %w", err)
	}

	networkAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceId(instanceId))
	if err != nil {
		return nil, fmt.Errorf("getting network adapters: %w", err)
	}

	var networkInfos []*northbound.NetworkInfo

	for _, instanceNetwork := range instanceNetworks {
		var networkAdapter *repositories.NetworkAdapter

		for _, adapter := range networkAdapters {
			if adapter.GetNetworkId().String() == instanceNetwork.GetId().String() {
				networkAdapter = adapter
				break
			}
		}

		if networkAdapter == nil {
			return nil, fmt.Errorf("network adapter not found for network %s", instanceNetwork.GetId().String())
		}

		ipAddresses, err := dbContext.IpAddresses().List(ctx, repositories.NewIpAddressFilter().WithNetworkAdapterId(networkAdapter.GetId()))
		if err != nil {
			return nil, fmt.Errorf("getting addresses of network adapter %s: %w", networkAdapter.GetId(), err)
		}

		addresses := make([]string, 0, len(ipAddresses))
		for _, ipAddress := range ipAddresses {
			addresses = append(addresses, ipAddress.GetAddress())
		}

		networkInfos = append(networkInfos, &northbound.NetworkInfo{
			Id:         instanceNetwork.GetId().String(),
			Name:       instanceNetwork.GetName(),
			MacAddress: networkAdapter.GetMacAddress(),
			Addresses:  addresses,
			Aliases:    networkAdapter.GetAliases(),
		})
	}

	image, err := imageIdentifier(ctx, dbContext, instance.GetImageId())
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
		Id:    instance.GetId().String(),
		Arch:  instance.GetArch(),
		Image: image,
		MachineSpec: &types.MachineSpec{
			CpuCores:  instance.GetCpuCount(),
			RamBytes:  instance.GetRamBytes(),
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
	case *repositories.VmDetails:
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

	case *repositories.MicoVmDetails:
		kernel, err := imageIdentifier(ctx, dbContext, &d.KernelImageId)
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

	return response, nil
}

func mapReservationStatus(status repositories.ReservationStatus) (northbound.ReservationStatus, error) {
	switch status {
	case repositories.ReservationStatusPending:
		return northbound.ReservationStatus_ReservationPending, nil
	case repositories.ReservationStatusConfirmed:
		return northbound.ReservationStatus_ReservationConfirmed, nil
	case repositories.ReservationStatusDispatched:
		return northbound.ReservationStatus_ReservationDispatched, nil
	case repositories.ReservationStatusPlaced:
		return northbound.ReservationStatus_ReservationPlaced, nil
	case repositories.ReservationStatusFailed:
		return northbound.ReservationStatus_ReservationFailed, nil
	default:
		return 0, fmt.Errorf("unknown reservation status: %s", status)
	}
}

func mapInstanceState(state repositories.InstanceState) (types.InstanceStatus, error) {
	switch state {
	case repositories.InstanceStateUnknown:
		return types.InstanceStatus_Creating, nil
	case repositories.InstanceStateRunning:
		return types.InstanceStatus_Running, nil
	case repositories.InstanceStateStopped:
		return types.InstanceStatus_Stopped, nil
	default:
		return 0, fmt.Errorf("unknown instance state: %s", state)
	}
}

func mapDesiredState(state repositories.InstanceState) (types.InstanceStatus, error) {
	switch state {
	case repositories.InstanceStateRunning:
		return types.InstanceStatus_Running, nil
	case repositories.InstanceStateStopped:
		return types.InstanceStatus_Stopped, nil
	default:
		return 0, fmt.Errorf("unknown desired instance state: %s", state)
	}
}

func (s *InstanceServiceServer) GetStatus(ctx context.Context, req *northbound.GetStatusRequest) (*northbound.GetStatusResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceId, err := identifierCache.InstanceId(ctx, req.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	instanceFilter := repositories.NewInstanceFilter().WithId(instanceId)

	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instanceStatus, err := mapInstanceState(instance.GetCurrentState())
	if err != nil {
		return nil, err
	}

	return &northbound.GetStatusResponse{
		Status: instanceStatus,
	}, nil
}
