package northbound

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils"
	"beanstack/internal/utils/lock"
	"context"
	"fmt"
	"net"
	"net/url"

	"github.com/The127/ioc"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type InstanceServiceServer struct {
	northbound.UnimplementedInstanceServiceServer
	instanceLocks *lock.Manager
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{
		instanceLocks: lock.NewManager(),
	}
}

func (s *InstanceServiceServer) DeleteInstance(ctx context.Context, req *northbound.DeleteInstanceRequest) (*northbound.DeleteInstanceResponse, error) {
	instanceId := uuid.MustParse(req.InstanceId)
	err := s.instanceLocks.TryLock(instanceId)
	if err != nil {
		return nil, fmt.Errorf("locking instance: %w", err)
	}
	defer s.instanceLocks.Unlock(instanceId)

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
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

	conn, err := grpc.NewClient(node.GetAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	agentClient := agent.NewInstanceServiceClient(conn)

	_, err = agentClient.ReconcileInstance(ctx, &agent.ReconcileInstanceRequest{
		InstanceId: req.InstanceId,
		State:      agent.InstanceState_Stopped,
	})
	if err != nil {
		return nil, fmt.Errorf("calling agent: %w", err)
	}

	instance.SetReservationStatus("deprovisioned")
	dbContext.Instances().Update(instance)

	return &northbound.DeleteInstanceResponse{}, nil
}

func (s *InstanceServiceServer) CreateInstance(ctx context.Context, req *northbound.CreateInstanceRequest) (*northbound.CreateInstanceResponse, error) {
	instanceId := uuid.MustParse(req.InstanceId)
	err := s.instanceLocks.TryLock(instanceId)
	if err != nil {
		return nil, fmt.Errorf("locking instance: %w", err)
	}
	defer s.instanceLocks.Unlock(instanceId)

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	networkIds := make([]uuid.UUID, 0, len(req.GetNetworks()))
	for _, networkInfo := range req.GetNetworks() {
		networkIds = append(networkIds, uuid.MustParse(networkInfo.GetNetworkId()))
	}

	networks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithIds(networkIds))
	if err != nil {
		return nil, fmt.Errorf("getting networks: %w", err)
	}

	if len(networks) != len(networkIds) {
		return nil, fmt.Errorf("not all networks exist")
	}

	schedulingFilter := repositories.SchedulingFilter{
		NodePool:        req.GetSchedulingInfo().GetNodePool(),
		SchedulingGroup: req.GetSchedulingInfo().GetGroup(),
		Arch:            req.GetArch(),
		CpuCount:        req.GetMachineSpec().GetCpuCores(),
		RamBytes:        req.GetMachineSpec().GetRamBytes(),
		DiskBytes:       req.GetMachineSpec().GetDiskBytes(),
	}
	node, err := dbContext.Nodes().FindNodeForScheduling(ctx, schedulingFilter)
	if err != nil {
		return nil, fmt.Errorf("finding node for scheduling: %w", err)
	}

	err = s.createReservation(ctx, scope, req, node, networkIds)
	if err != nil {
		return nil, fmt.Errorf("creating reservation: %w", err)
	}

	conn, err := grpc.NewClient(node.GetAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	agentClient := agent.NewInstanceServiceClient(conn)

	networkInfos := make([]*agent.NetworkInfo, 0, len(networks))
	for i, network := range networks {
		networkInfos = append(networkInfos, &agent.NetworkInfo{
			Vni:        network.GetVni(),
			MacAddress: req.GetNetworks()[i].GetMacAddress(),
		})
	}

	_, err = agentClient.ReconcileInstance(ctx, &agent.ReconcileInstanceRequest{
		State:       agent.InstanceState_Running,
		InstanceId:  req.InstanceId,
		ImageInfo:   req.GetImageInfo(),
		MachineSpec: req.GetMachineSpec(),
		Networks:    networkInfos,
		CloudInit:   req.GetCloudInit(),
	})
	if err != nil {
		return nil, fmt.Errorf("calling agent: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(uuid.MustParse(req.InstanceId)))
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	instance.SetReservationStatus("confirmed")
	dbContext.Instances().Update(instance)

	return &northbound.CreateInstanceResponse{}, nil
}

func (s *InstanceServiceServer) createReservation(ctx context.Context, scope *ioc.DependencyProvider, req *northbound.CreateInstanceRequest, node *repositories.Node, networkIds []uuid.UUID) error {
	innerScope := scope.NewScope()
	defer utils.IgnoreError(innerScope.Close)

	dbFactory := ioc.GetDependency[db.Factory](innerScope)
	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	node.SetCpuCountReserved(node.GetCpuCountReserved() + req.GetMachineSpec().GetCpuCores())
	node.SetRamBytesReserved(node.GetRamBytesReserved() + req.GetMachineSpec().GetRamBytes())
	node.SetDiskBytesReserved(node.GetDiskBytesReserved() + req.GetMachineSpec().GetDiskBytes())

	dbContext.Nodes().Update(node)

	instance := repositories.NewInstance(
		uuid.MustParse(req.InstanceId),
		node.GetId(),
		req.GetSchedulingInfo().GetNodePool(),
		req.GetArch(),
		req.GetSchedulingInfo().GetGroup(),
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		networkIds,
		req.GetCloudInit().Meta,
		req.GetCloudInit().Vendor,
		req.GetCloudInit().User,
		req.GetCloudInit().Network,
	)
	dbContext.Instances().Insert(instance)

	for i, networkId := range networkIds {
		networkAdapter := repositories.NewNetworkAdapter(
			instance.GetId(),
			networkId,
			req.GetNetworks()[i].GetMacAddress(),
		)
		dbContext.NetworkAdapters().Insert(networkAdapter)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func (s *InstanceServiceServer) OpenSerialConsole(ctx context.Context, req *northbound.OpenSerialConsoleRequest) (*northbound.OpenSerialConsoleResponse, error) {
	instanceId := uuid.MustParse(req.InstanceId)
	err := s.instanceLocks.TryLock(instanceId)
	if err != nil {
		return nil, fmt.Errorf("locking instance: %w", err)
	}
	defer s.instanceLocks.Unlock(instanceId)

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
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
	conn, err := grpc.NewClient(node.GetAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	agentClient := agent.NewInstanceServiceClient(conn)

	agentResponse, err := agentClient.OpenSerialConsole(ctx, &agent.OpenSerialConsoleRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling agent to open serial terminal: %w", err)
	}

	terminalAddress, err := replacePort(node.GetAddress(), string(agentResponse.GetPort()))
	if err != nil {
		return nil, fmt.Errorf("replacing port in address: %w", err)
	}

	return &northbound.OpenSerialConsoleResponse{
		Address: terminalAddress,
	}, nil
}

func replacePort(rawURL string, newPort string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	host := u.Hostname()
	if host == "" {
		return "", fmt.Errorf("url has no host")
	}

	u.Host = net.JoinHostPort(host, newPort)
	return u.String(), nil
}
