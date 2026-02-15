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

type VmServiceServer struct {
	proto.UnimplementedVmServiceServer
}

func NewVmServiceServer() *VmServiceServer {
	return &VmServiceServer{}
}

func (s *VmServiceServer) ReconcileVm(ctx context.Context, req *proto.ReconcileVmRequest) (*proto.ReconcileVmResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vmId := uuid.MustParse(req.GetVmId())
	vm, err := dbContext.Vms().FirstOrNil(ctx, repositories.NewVmFilter().WithId(vmId))
	if err != nil {
		return nil, fmt.Errorf("getting vm: %w", err)
	}

	if vm == nil {
		err := s.createVm(ctx, dbContext, req)
		if err != nil {
			return nil, fmt.Errorf("creating vm: %w", err)
		}
	} else {
		var state types.VmState
		switch req.State {
		case proto.VmState_VmStopped:
			state = types.VmStateStopped
		case proto.VmState_VmRunning:
			state = types.VmStateRunning
		default:
			return nil, fmt.Errorf("unsupported vm state: %s", req.State)
		}

		vm.SetState(state)

		// TODO: networks, size etc

		dbContext.Vms().Update(vm)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileVM(vmId)

	return &proto.ReconcileVmResponse{}, nil
}

func (s *VmServiceServer) createVm(ctx context.Context, dbContext db.Context, req *proto.ReconcileVmRequest) error {
	vmId := uuid.MustParse(req.GetVmId())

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
		networkAdapter := repositories.NewVmNetworkAdapter(vmId, network.GetId(), adapterName, networkInfo.GetMacAddress())
		dbContext.NetworkAdapters().Insert(networkAdapter)

		networkAdapterIds = append(networkAdapterIds, networkAdapter.GetId())
	}

	for _, volumeInfo := range req.GetVolumes() {
		volume := repositories.NewVolume(uuid.MustParse(volumeInfo.GetId()), vmId, volumeInfo.GetSerial(), volumeInfo.GetPool(), volumeInfo.GetName())
		dbContext.Volumes().Insert(volume)
	}

	vm := repositories.NewVm(
		vmId,
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetReadonlyDisk(),
		req.GetImageInfo().GetUrl(),
		req.GetImageInfo().GetDigest(),
		networkAdapterIds,
		req.GetCloudInit().Meta,
		req.GetCloudInit().Vendor,
		req.GetCloudInit().User,
		req.GetCloudInit().Network,
		types.VmStateRunning,
	)

	dbContext.Vms().Insert(vm)
	return nil
}

func (s *VmServiceServer) OpenSerialConsole(ctx context.Context, req *proto.OpenVmSerialConsoleRequest) (*proto.OpenVmSerialConsoleResponse, error) {
	scope := interceptors.GetScope(ctx)

	terminalService := ioc.GetDependency[services.TerminalService](scope)
	waitChannel := terminalService.WaitForTerminalReady(uuid.MustParse(req.GetInstanceId()))

	qemuManagerConn, err := grpc.NewClient(config.C.QemuManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating qemu manager grpc client: %w", err)
	}

	qemuManager := qemu.NewQemuServiceClient(qemuManagerConn)

	_, err = qemuManager.StartTerminalServer(ctx, &qemu.StartTerminalServerRequest{
		VmId: req.GetInstanceId(),
	})
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	select {
	case terminalResponse := <-waitChannel:
		return &proto.OpenVmSerialConsoleResponse{
			Port: int32(terminalResponse.Port),
		}, nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-time.After(time.Second * 5):
		return nil, fmt.Errorf("starting terminal server timed out")
	}
}
