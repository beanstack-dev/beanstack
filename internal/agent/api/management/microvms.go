package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/random"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type MicroVmServiceServer struct {
	proto.UnimplementedMicroVmServiceServer
}

func NewMicroVmServiceServer() *MicroVmServiceServer {
	return &MicroVmServiceServer{}
}

func (s *MicroVmServiceServer) CreateMicroVm(ctx context.Context, req *proto.CreateMicroVmRequest) (*proto.CreateMicroVmResponse, error) {
	/*scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microVmId := uuid.MustParse(req.GetMicroVmId())
	microVm, err := dbContext.MicroVms().FirstOrNil(ctx, repositories.NewMicroVmFilter().WithId(microVmId))
	if err != nil {
		return nil, fmt.Errorf("getting microvm: %w", err)
	}

	if microVm == nil {
		err := s.createMicroVm(ctx, dbContext, req)
		if err != nil {
			return nil, fmt.Errorf("creating microvm: %w", err)
		}
	} else {
		var state types.MicroVmState
		switch req.GetState() {
		case proto.MicroVmState_MicroVmStopped:
			state = types.MicroVmStateStopped
		case proto.MicroVmState_MicroVmRunning:
			state = types.MicroVmStateRunning
		default:
			return nil, fmt.Errorf("unknown microvm state: %s", req.GetState().String())
		}

		microVm.SetState(state)

		// TODO: sync networks etc

		dbContext.MicroVms().Update(microVm)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileMicroVm(microVmId)
	*/

	return &proto.CreateMicroVmResponse{}, nil
}

func (s *MicroVmServiceServer) createMicroVm(ctx context.Context, dbContext db.Context, req *proto.CreateMicroVmRequest) error {
	logger := logging.FromContext(ctx)
	microVmId := uuid.MustParse(req.GetMicroVmId())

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
		networkAdapter := repositories.NewMicroVmNetworkAdapter(microVmId, network.GetId(), adapterName, networkInfo.GetMacAddress())
		dbContext.NetworkAdapters().Insert(networkAdapter)

		networkAdapterIds = append(networkAdapterIds, networkAdapter.GetId())

		logger.Infof("Created network adapter %s for network %d", adapterName, vni)
	}

	microVm := repositories.NewMicroVm(
		microVmId,
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetReadonlyDisk(),
		req.GetImageInfo().GetUrl(),
		req.GetImageInfo().GetDigest(),
		networkAdapterIds,
		req.GetKernel(),
		types.MicroVmStateRunning,
	)
	dbContext.MicroVms().Insert(microVm)

	return nil
}

func (s *MicroVmServiceServer) ModifyMicroVm(ctx context.Context, req *proto.ModifyMicroVmRequest) (*proto.ModifyMicroVmResponse, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *MicroVmServiceServer) StartMicroVm(ctx context.Context, req *proto.StartMicroVmRequest) (*proto.StartMicroVmResponse, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *MicroVmServiceServer) StopMicroVm(ctx context.Context, req *proto.StopMicroVmRequest) (*proto.StopMicroVmResponse, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *MicroVmServiceServer) RestartMicroVm(ctx context.Context, req *proto.RestartMicroVmRequest) (*proto.RestartMicroVmResponse, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *MicroVmServiceServer) DeleteMicroVm(ctx context.Context, req *proto.DeleteMicroVmRequest) (*proto.DeleteMicroVmResponse, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *MicroVmServiceServer) OpenSerialConsole(ctx context.Context, req *proto.OpenMicrovmSerialConsoleRequest) (*proto.OpenMicrovmSerialConsoleResponse, error) {
	return nil, fmt.Errorf("not implemented")
}
