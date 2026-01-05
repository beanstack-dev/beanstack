package management

import (
	qemu "beanstack/api/qemumanager"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/random"
	"context"
	"fmt"
	"time"

	proto "beanstack/api/agent/management"

	"github.com/The127/ioc"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type InstanceServiceServer struct {
	proto.UnimplementedInstanceServiceServer
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) ReconcileInstance(ctx context.Context, req *proto.ReconcileInstanceRequest) (*proto.ReconcileInstanceResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instanceId := uuid.MustParse(req.GetInstanceId())
	instance, err := dbContext.Instances().FirstOrNil(ctx, repositories.NewInstanceFilter().WithId(instanceId))
	if err != nil {
		return nil, fmt.Errorf("getting instance: %w", err)
	}

	if instance == nil {
		err := s.createInstance(ctx, dbContext, req)
		if err != nil {
			return nil, fmt.Errorf("creating instance: %w", err)
		}
	} else {
		// TODO: sync instance state, networks, size etc
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileVM(instanceId)

	return &proto.ReconcileInstanceResponse{}, nil
}

func (s *InstanceServiceServer) createInstance(ctx context.Context, dbContext db.Context, req *proto.ReconcileInstanceRequest) error {
	instanceId := uuid.MustParse(req.GetInstanceId())

	networkAdapterIds := make([]uuid.UUID, 0, len(req.GetNetworks()))

	for _, networkInfo := range req.GetNetworks() {
		vni := int(networkInfo.GetVni())
		network, err := dbContext.Networks().FirstOrNil(ctx, repositories.NewNetworkFilter().WithVni(vni))
		if err != nil {
			return fmt.Errorf("getting network %d from database: %w", vni, err)
		}

		if network == nil {
			network = repositories.NewNetwork(vni, fmt.Sprintf("br%d", vni), fmt.Sprintf("vxlan%d", vni))
			dbContext.Networks().Insert(network)
		}

		adapterName := fmt.Sprintf("tap_%s", random.AlphaNumeric(10))
		networkAdapter := repositories.NewNetworkAdapter(instanceId, network.GetId(), adapterName, networkInfo.GetMacAddress())
		dbContext.NetworkAdapters().Insert(networkAdapter)

		networkAdapterIds = append(networkAdapterIds, networkAdapter.GetId())
	}

	for _, volumeInfo := range req.GetVolumes() {
		volume := repositories.NewVolume(uuid.MustParse(volumeInfo.GetId()), instanceId, volumeInfo.GetSerial(), volumeInfo.GetPool(), volumeInfo.GetName())
		dbContext.Volumes().Insert(volume)
	}

	instance := repositories.NewInstance(
		instanceId,
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetImageInfo().GetUrl(),
		req.GetImageInfo().GetDigest(),
		networkAdapterIds,
		req.GetCloudInit().Meta,
		req.GetCloudInit().Vendor,
		req.GetCloudInit().User,
		req.GetCloudInit().Network,
		types.InstanceStateRunning,
	)

	dbContext.Instances().Insert(instance)
	return nil
}

func (s *InstanceServiceServer) OpenSerialConsole(ctx context.Context, req *proto.OpenSerialConsoleRequest) (*proto.OpenSerialConsoleResponse, error) {
	scope := interceptors.GetScope(ctx)

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(uuid.MustParse(req.InstanceId))

	qemuManagerConn, err := grpc.NewClient(config.C.QemuManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating qemu manager grpc client: %w", err)
	}

	qemuManager := qemu.NewQemuServiceClient(qemuManagerConn)

	_, err = qemuManager.StartTerminalServer(ctx, &qemu.StartTerminalServerRequest{
		InstanceId: req.InstanceId,
	})
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	select {
	case terminalResponse := <-waitChannel:
		return &proto.OpenSerialConsoleResponse{
			Port: int32(terminalResponse.Port),
		}, nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-time.After(time.Second * 5):
		return nil, fmt.Errorf("starting terminal server timed out")
	}
}
