package northbound

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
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

	instanceId := uuid.MustParse(req.InstanceId)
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
	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	agentClient := agent.NewVmServiceClient(conn)

	_, err = agentClient.ReconcileVm(ctx, &agent.ReconcileVmRequest{
		VmId:  req.InstanceId,
		State: agent.VmState_VmStopped,
	})
	if err != nil {
		return nil, fmt.Errorf("calling agent to reconcile vm: %w", err)
	}

	instance.SetReservationStatus("deprovisioned")
	dbContext.Instances().Update(instance)

	return &northbound.DeleteInstanceResponse{}, nil
}

func (s *InstanceServiceServer) CreateInstance(ctx context.Context, req *northbound.CreateInstanceRequest) (*northbound.CreateInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	schedulingFilter := repositories.SchedulingFilter{
		NodePool:        req.GetSchedulingInfo().GetNodePool(),
		SchedulingGroup: req.GetSchedulingInfo().GetGroup(),
		Arch:            req.GetSchedulingInfo().GetArch(),
		CpuCount:        req.GetMachineSpec().GetCpuCores(),
		RamBytes:        req.GetMachineSpec().GetRamBytes(),
		DiskBytes:       req.GetMachineSpec().GetDiskBytes(),
	}
	node, err := dbContext.Nodes().FindNodeForScheduling(ctx, schedulingFilter)
	if err != nil {
		return nil, fmt.Errorf("finding node for scheduling: %w", err)
	}

	err = s.createReservation(ctx, scope, req, node)
	if err != nil {
		return nil, fmt.Errorf("creating reservation: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(uuid.MustParse(req.Id)))
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetReservationStatus("confirmed")
	dbContext.Instances().Update(instance)

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileInstance(instance.GetId())

	return &northbound.CreateInstanceResponse{
		Id: instance.GetId().String(),
	}, nil
}

func (s *InstanceServiceServer) createReservation(ctx context.Context, scope *ioc.DependencyProvider, req *northbound.CreateInstanceRequest, node *repositories.Node) error {
	innerScope := scope.NewScope()
	defer utils.IgnoreError(innerScope.Close)

	dbFactory := ioc.GetDependency[db.Factory](innerScope)
	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](innerScope)

	networkIds := make([]uuid.UUID, 0, len(req.GetNetworks()))
	for _, networkInfo := range req.GetNetworks() {
		networkId, err := identifierCache.NetworkId(ctx, networkInfo.NetworkIdentifier)
		if err != nil {
			return fmt.Errorf("getting network id: %w", err)
		}

		networkIds = append(networkIds, networkId)
	}

	networks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithIds(networkIds))
	if err != nil {
		return fmt.Errorf("getting networks: %w", err)
	}

	if len(networks) != len(networkIds) {
		return fmt.Errorf("not all networks exist")
	}

	node.SetCpuCountReserved(node.GetCpuCountReserved() + req.GetMachineSpec().GetCpuCores())
	node.SetRamBytesReserved(node.GetRamBytesReserved() + req.GetMachineSpec().GetRamBytes())
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() + req.GetMachineSpec().GetDiskBytes())

	dbContext.Nodes().Update(node)

	id, name, err := ParseIdAndName(req.Id, req.Name)
	if err != nil {
		return fmt.Errorf("parsing id and name: %w", err)
	}

	var details repositories.InstanceDetails
	switch d := req.GetDetails().(type) {
	case *northbound.CreateInstanceRequest_VmDetails:
		details = repositories.NewVmDetails(
			d.VmDetails.GetCloudInit().Meta,
			d.VmDetails.GetCloudInit().Vendor,
			d.VmDetails.GetCloudInit().User,
			d.VmDetails.GetCloudInit().Network,
		)

	case *northbound.CreateInstanceRequest_MicroVmDetails:
		details = repositories.NewMicoVmDetails(
			d.MicroVmDetails.Kernel,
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

		var user *repositories.ContainerDetailsUser
		if d.ContainerDetails.User != nil {
			user = &repositories.ContainerDetailsUser{
				Uid: d.ContainerDetails.GetUser().GetUid(),
				Gid: d.ContainerDetails.GetUser().GetGid(),
			}
		}

		details = repositories.NewContainerDetails(
			d.ContainerDetails.GetHostname(),
			process,
			user,
		)

	default:
		return fmt.Errorf("unsupported instance details type: %T", req.GetDetails())
	}

	instance := repositories.NewInstance(
		id,
		name,
		repositories.InstanceStateRunning,
		node.GetId(),
		req.GetImageInfo().GetUrl(),
		req.GetImageInfo().GetDigest(),
		req.GetSchedulingInfo().GetNodePool(),
		req.GetSchedulingInfo().GetArch(),
		req.GetSchedulingInfo().GetGroup(),
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetReadonlyDisk(),
		networkIds,
		details,
	)
	dbContext.Instances().Insert(instance)

	for i, networkId := range networkIds {
		networkAdapter := repositories.NewNetworkAdapter(
			instance.GetId(),
			networkId,
			req.GetNetworks()[i].GetMacAddress(),
			networks[i].GetVni(),
		)
		dbContext.NetworkAdapters().Insert(networkAdapter)
	}

	reconciliationState := repositories.NewInstanceReconciliationState(instance.GetId(), 0)
	dbContext.InstanceReconciliationStates().Upsert(reconciliationState)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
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
			BaseInfo: &northbound.InstanceBaseInfo{
				InstanceId: instance.GetId().String(),
				Name:       instance.GetName(),
				Kind:       string(instance.GetKind()),
			},
		})
		if err != nil {
			return fmt.Errorf("sending instance: %w", err)
		}
	}

	return nil
}

func (s *InstanceServiceServer) GetInstance(ctx context.Context, req *northbound.GetInstanceRequest) (*northbound.GetInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	InstanceId, err := identifierCache.InstanceId(ctx, req.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	instanceFilter := repositories.NewInstanceFilter().WithId(InstanceId)
	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	return &northbound.GetInstanceResponse{
		BaseInfo: &northbound.InstanceBaseInfo{
			InstanceId: instance.GetId().String(),
			Name:       instance.GetName(),
			Kind:       string(instance.GetKind()),
		},
	}, nil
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
	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}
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
	}

	terminalAddress := fmt.Sprintf("%s:%d", node.GetAddress(), port)

	return &northbound.OpenSerialConsoleResponse{
		Address: terminalAddress,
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

	instanceFilter := repositories.NewInstanceFilter().WithId(instanceId)
	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetDesiredState(repositories.InstanceStateStopped)

	dbContext.Instances().Update(instance)
	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileInstance(instance.GetId())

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

	instanceFilter := repositories.NewInstanceFilter().WithId(instanceId)
	instance, err := dbContext.Instances().First(ctx, instanceFilter)
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetDesiredState(repositories.InstanceStateRunning)

	dbContext.Instances().Update(instance)
	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileInstance(instance.GetId())

	return &northbound.StartInstanceResponse{}, nil
}
