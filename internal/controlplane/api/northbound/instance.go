package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

type InstanceServiceServer struct {
	northboundconnect.UnimplementedInstanceServiceHandler
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) mediator(ctx context.Context) mediatr.Mediator {
	return ioc.GetDependency[mediatr.Mediator](interceptors.GetScope(ctx))
}

func (s *InstanceServiceServer) CreateInstance(ctx context.Context, req *connect.Request[northbound.CreateInstanceRequest]) (*connect.Response[northbound.CreateInstanceResponse], error) {
	command, err := createInstanceCommandOf(req.Msg)
	if err != nil {
		return nil, err
	}

	result, err := mediatr.Send[commands.CreateInstanceResult](ctx, s.mediator(ctx), command)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.CreateInstanceResponse{
		Id: result.ID.String(),
	}), nil
}

func (s *InstanceServiceServer) ModifyInstance(_ context.Context, _ *connect.Request[northbound.ModifyInstanceRequest]) (*connect.Response[northbound.ModifyInstanceResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("modifying an instance is not supported yet"))
}

func (s *InstanceServiceServer) InspectInstance(ctx context.Context, req *connect.Request[northbound.InspectInstanceRequest]) (*connect.Response[northbound.InspectInstanceResponse], error) {
	result, err := mediatr.Send[queries.InspectInstanceResult](ctx, s.mediator(ctx), queries.InspectInstanceQuery{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	resp, err := inspectInstanceResponseOf(result)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(resp), nil
}

func (s *InstanceServiceServer) GetStatus(ctx context.Context, req *connect.Request[northbound.GetStatusRequest]) (*connect.Response[northbound.GetStatusResponse], error) {
	result, err := mediatr.Send[queries.GetInstanceStatusResult](ctx, s.mediator(ctx), queries.GetInstanceStatusQuery{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	instanceStatus, err := mapInstanceState(result.Instance.GetCurrentState())
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.GetStatusResponse{
		Status: instanceStatus,
	}), nil
}

func (s *InstanceServiceServer) StartInstance(ctx context.Context, req *connect.Request[northbound.StartInstanceRequest]) (*connect.Response[northbound.StartInstanceResponse], error) {
	_, err := mediatr.Send[commands.StartInstanceResult](ctx, s.mediator(ctx), commands.StartInstanceCommand{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.StartInstanceResponse{}), nil
}

func (s *InstanceServiceServer) RestartInstance(ctx context.Context, req *connect.Request[northbound.RestartInstanceRequest]) (*connect.Response[northbound.RestartInstanceResponse], error) {
	_, err := mediatr.Send[commands.RestartInstanceResult](ctx, s.mediator(ctx), commands.RestartInstanceCommand{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.RestartInstanceResponse{}), nil
}

func (s *InstanceServiceServer) StopInstance(ctx context.Context, req *connect.Request[northbound.StopInstanceRequest]) (*connect.Response[northbound.StopInstanceResponse], error) {
	_, err := mediatr.Send[commands.StopInstanceResult](ctx, s.mediator(ctx), commands.StopInstanceCommand{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.StopInstanceResponse{}), nil
}

func (s *InstanceServiceServer) ListInstances(ctx context.Context, _ *connect.Request[northbound.ListInstanceRequest], stream *connect.ServerStream[northbound.ListInstanceResponse]) error {
	result, err := mediatr.Send[queries.ListInstancesResult](ctx, s.mediator(ctx), queries.ListInstancesQuery{})
	if err != nil {
		return err
	}

	for _, instance := range result.Instances {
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

func (s *InstanceServiceServer) DeleteInstance(ctx context.Context, req *connect.Request[northbound.DeleteInstanceRequest]) (*connect.Response[northbound.DeleteInstanceResponse], error) {
	_, err := mediatr.Send[commands.DeleteInstanceResult](ctx, s.mediator(ctx), commands.DeleteInstanceCommand{
		Identifier: req.Msg.GetIdentifier(),
		Force:      req.Msg.GetForce(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.DeleteInstanceResponse{}), nil
}

func (s *InstanceServiceServer) OpenSerialConsole(ctx context.Context, req *connect.Request[northbound.OpenSerialConsoleRequest]) (*connect.Response[northbound.OpenSerialConsoleResponse], error) {
	result, err := mediatr.Send[commands.OpenSerialConsoleResult](ctx, s.mediator(ctx), commands.OpenSerialConsoleCommand{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.OpenSerialConsoleResponse{
		Host: result.Host,
		Port: result.Port,
	}), nil
}

func createInstanceCommandOf(req *northbound.CreateInstanceRequest) (commands.CreateInstanceCommand, error) {
	id, name, err := ParseIDAndName(req.GetId(), req.GetName())
	if err != nil {
		return commands.CreateInstanceCommand{}, fmt.Errorf("parsing id and name: %w", err)
	}

	details, err := instanceDetailsOf(req)
	if err != nil {
		return commands.CreateInstanceCommand{}, err
	}

	desiredState := repositories.InstanceStateStopped
	if req.GetStartImmediately() {
		desiredState = repositories.InstanceStateRunning
	}

	networks := make([]commands.CreateInstanceNetwork, 0, len(req.GetNetworks()))
	for _, networkInfo := range req.GetNetworks() {
		identifier := networkInfo.GetId()
		if identifier == "" {
			identifier = networkInfo.GetName()
		}

		networks = append(networks, commands.CreateInstanceNetwork{
			Identifier: identifier,
			MacAddress: networkInfo.GetMacAddress(),
			Addresses:  networkInfo.GetAddresses(),
			Aliases:    networkInfo.GetAliases(),
		})
	}

	return commands.CreateInstanceCommand{
		ID:              id,
		Name:            name,
		Image:           req.GetImage(),
		Arch:            req.GetArch(),
		NodePool:        req.GetSchedulingInfo().GetNodePool(),
		SchedulingGroup: req.GetSchedulingInfo().GetGroup(),
		CPUCount:        req.GetMachineSpec().GetCpuCores(),
		RAMBytes:        req.GetMachineSpec().GetRamBytes(),
		DiskBytes:       req.GetMachineSpec().GetDiskBytes(),
		ReadonlyDisk:    req.GetReadonlyDisk(),
		DesiredState:    desiredState,
		Networks:        networks,
		Details:         details,
	}, nil
}

func instanceDetailsOf(req *northbound.CreateInstanceRequest) (commands.InstanceDetails, error) {
	switch d := req.GetDetails().(type) {
	case *northbound.CreateInstanceRequest_VmDetails:
		return commands.VMDetails{
			CloudInit: cloudInitOf(d.VmDetails.GetCloudInit()),
		}, nil

	case *northbound.CreateInstanceRequest_MicroVmDetails:
		return commands.MicroVMDetails{
			Kernel:    d.MicroVmDetails.GetKernel(),
			CloudInit: cloudInitOf(d.MicroVmDetails.GetCloudInit()),
		}, nil

	case *northbound.CreateInstanceRequest_ContainerDetails:
		return commands.ContainerDetails{
			Process: containerProcessOf(d.ContainerDetails.GetProcess()),
		}, nil

	default:
		return nil, fmt.Errorf("unsupported instance details type: %T", req.GetDetails())
	}
}

func cloudInitOf(cloudInit *types.CloudInitData) commands.CloudInit {
	return commands.CloudInit{
		Meta:    cloudInit.GetMeta(),
		Vendor:  cloudInit.GetVendor(),
		User:    cloudInit.GetUser(),
		Network: cloudInit.GetNetwork(),
	}
}

func containerProcessOf(process *types.ContainerProcess) *repositories.ContainerDetailsProcess {
	if process == nil {
		return nil
	}

	var terminal *bool
	if process.GetTerminal() != nil {
		terminal = &process.Terminal.Value
	}

	var noNewPrivileges *bool
	if process.GetNoNewPrivileges() != nil {
		noNewPrivileges = &process.NoNewPrivileges.Value
	}

	return &repositories.ContainerDetailsProcess{
		Args:            process.GetArgs(),
		Cwd:             process.GetCwd(),
		Env:             process.GetEnv(),
		Terminal:        terminal,
		NoNewPrivileges: noNewPrivileges,
	}
}

func inspectInstanceResponseOf(result queries.InspectInstanceResult) (*northbound.InspectInstanceResponse, error) {
	instance := result.Instance

	networkInfos := make([]*northbound.NetworkInfo, 0, len(result.Networks))
	for _, network := range result.Networks {
		networkInfos = append(networkInfos, &northbound.NetworkInfo{
			Id:         network.Network.GetID().String(),
			Name:       network.Network.GetName(),
			MacAddress: network.Adapter.GetMacAddress(),
			Addresses:  network.Addresses,
			Aliases:    network.Adapter.GetAliases(),
		})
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
		Image: result.Image,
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

	case *repositories.MicroVMDetails:
		response.Details = &northbound.InspectInstanceResponse_MicroVmDetails{
			MicroVmDetails: &northbound.MicroVmDetails{
				Kernel: result.Kernel,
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
