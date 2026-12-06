package sweeper

import (
	"beanstack/api/containermanager"
	"beanstack/api/microvmmanager"
	qemu "beanstack/api/qemumanager"
	protoTypes "beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/The127/go-clock"

	"codeberg.org/gwenya/go-fanout"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	sweepInterval  = 30 * time.Second
	managerTimeout = 15 * time.Second
)

type Sweeper interface {
	Run(ctx context.Context)
}

type sweeper struct {
	clock               clock.Service
	dbFactory           db.Factory
	eventFanout         fanout.Fanout[*protoTypes.Event]
	qemuManagerAPI      string
	microVMManagerAPI   string
	containerManagerAPI string
}

func New(
	clk clock.Service,
	dbFactory db.Factory,
	eventFanout fanout.Fanout[*protoTypes.Event],
	qemuManagerAPI string,
	microVMManagerAPI string,
	containerManagerAPI string,
) Sweeper {
	return &sweeper{
		clock:               clk,
		dbFactory:           dbFactory,
		eventFanout:         eventFanout,
		qemuManagerAPI:      qemuManagerAPI,
		microVMManagerAPI:   microVMManagerAPI,
		containerManagerAPI: containerManagerAPI,
	}
}

func (s *sweeper) Run(ctx context.Context) {
	ticker := time.NewTicker(sweepInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			s.sweep(ctx)
		}
	}
}

func (s *sweeper) sweep(ctx context.Context) {
	logger := logging.FromContext(ctx)

	err := s.sweepVms(ctx)
	if err != nil {
		logger.Warnf("sweeping vm states: %s", err)
	}

	err = s.sweepMicroVms(ctx)
	if err != nil {
		logger.Warnf("sweeping microvm states: %s", err)
	}

	err = s.sweepContainers(ctx)
	if err != nil {
		logger.Warnf("sweeping container states: %s", err)
	}
}

func (s *sweeper) sweepVms(ctx context.Context) error {
	conn, err := grpc.NewClient(s.qemuManagerAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating qemu manager grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "qemu manager connection")

	callCtx, cancel := context.WithTimeout(ctx, managerTimeout)
	defer cancel()

	response, err := qemu.NewQemuServiceClient(conn).ListVMStates(callCtx, &qemu.ListVMStatesRequest{})
	if err != nil {
		return fmt.Errorf("listing vm states: %w", err)
	}

	reported := make(map[uuid.UUID]types.VMState, len(response.GetStates()))

	for _, entry := range response.GetStates() {
		id, err := uuid.Parse(entry.GetId())
		if err != nil {
			return fmt.Errorf("parsing vm id %q: %w", entry.GetId(), err)
		}

		state, known, err := vmRowState(entry.GetState())
		if err != nil {
			return err
		}

		if !known {
			continue
		}

		reported[id] = state
	}

	dbContext, err := s.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	vms, err := dbContext.Vms().List(ctx, repositories.NewVMFilter())
	if err != nil {
		return fmt.Errorf("listing vms: %w", err)
	}

	logger := logging.FromContext(ctx)

	for _, vm := range vms {
		state, ok := reported[vm.GetID()]
		if !ok {
			continue
		}

		if vm.GetState() == state {
			continue
		}

		logger.Warnf("repairing vm %s state %s -> %s", vm.GetID(), vm.GetState(), state)
		vm.SetState(state)
		dbContext.Vms().Update(vm)
		s.publishStateEvent(vm.GetID(), state == types.VMStateRunning)
	}

	return s.save(ctx, dbContext)
}

func (s *sweeper) sweepMicroVms(ctx context.Context) error {
	conn, err := grpc.NewClient(s.microVMManagerAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating microvm manager grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "microvm manager connection")

	callCtx, cancel := context.WithTimeout(ctx, managerTimeout)
	defer cancel()

	response, err := microvmmanager.NewMicroVmServiceClient(conn).ListVMStates(callCtx, &microvmmanager.ListVMStatesRequest{})
	if err != nil {
		return fmt.Errorf("listing microvm states: %w", err)
	}

	reported := make(map[uuid.UUID]types.MicroVMState, len(response.GetStates()))

	for _, entry := range response.GetStates() {
		id, err := uuid.Parse(entry.GetId())
		if err != nil {
			return fmt.Errorf("parsing microvm id %q: %w", entry.GetId(), err)
		}

		state, known, err := microVMRowState(entry.GetState())
		if err != nil {
			return err
		}

		if !known {
			continue
		}

		reported[id] = state
	}

	dbContext, err := s.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	microVms, err := dbContext.MicroVms().List(ctx, repositories.NewMicroVMFilter())
	if err != nil {
		return fmt.Errorf("listing microvms: %w", err)
	}

	logger := logging.FromContext(ctx)

	for _, microVM := range microVms {
		state, ok := reported[microVM.GetID()]
		if !ok {
			continue
		}

		if microVM.GetState() == state {
			continue
		}

		logger.Warnf("repairing microvm %s state %s -> %s", microVM.GetID(), microVM.GetState(), state)
		microVM.SetState(state)
		dbContext.MicroVms().Update(microVM)
		s.publishStateEvent(microVM.GetID(), state == types.MicroVMStateRunning)
	}

	return s.save(ctx, dbContext)
}

func (s *sweeper) sweepContainers(ctx context.Context) error {
	conn, err := grpc.NewClient(s.containerManagerAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating container manager grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "container manager connection")

	callCtx, cancel := context.WithTimeout(ctx, managerTimeout)
	defer cancel()

	response, err := containermanager.NewContainerServiceClient(conn).ListContainerStates(callCtx, &containermanager.ListContainerStatesRequest{})
	if err != nil {
		return fmt.Errorf("listing container states: %w", err)
	}

	reported := make(map[uuid.UUID]types.ContainerState, len(response.GetStates()))

	for _, entry := range response.GetStates() {
		id, err := uuid.Parse(entry.GetId())
		if err != nil {
			return fmt.Errorf("parsing container id %q: %w", entry.GetId(), err)
		}

		state, known, err := containerRowState(entry.GetState())
		if err != nil {
			return err
		}

		if !known {
			continue
		}

		reported[id] = state
	}

	dbContext, err := s.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	containers, err := dbContext.Containers().List(ctx, repositories.NewContainerFilter())
	if err != nil {
		return fmt.Errorf("listing containers: %w", err)
	}

	logger := logging.FromContext(ctx)

	for _, container := range containers {
		if container.GetState() == types.ContainerStateDeleted {
			continue
		}

		state, ok := reported[container.GetID()]
		if !ok {
			continue
		}

		if container.GetState() == state {
			continue
		}

		logger.Warnf("repairing container %s state %s -> %s", container.GetID(), container.GetState(), state)
		container.SetState(state)
		dbContext.Containers().Update(container)
		s.publishStateEvent(container.GetID(), state == types.ContainerStateRunning)
	}

	return s.save(ctx, dbContext)
}

func (s *sweeper) publishStateEvent(id uuid.UUID, running bool) {
	instanceEvent := &protoTypes.InstanceEvent{
		InstanceId: id.String(),
	}

	if running {
		instanceEvent.Kind = &protoTypes.InstanceEvent_StartedEvent{
			StartedEvent: &protoTypes.InstanceStartedEvent{},
		}
	} else {
		instanceEvent.Kind = &protoTypes.InstanceEvent_StoppedEvent{
			StoppedEvent: &protoTypes.InstanceStoppedEvent{
				GuestInitiated: false,
			},
		}
	}

	s.eventFanout.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(s.clock.Now().UnixMilli()),
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: instanceEvent,
		},
	})
}

func (s *sweeper) save(ctx context.Context, dbContext db.Context) error {
	err := dbContext.SaveChanges(ctx)
	if errors.Is(err, repositories.ErrConcurrentUpdate) {
		logging.FromContext(ctx).Infof("state sweep lost to a concurrent update, next tick repairs")
		return nil
	}

	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func vmRowState(state qemu.VmPowerState) (types.VMState, bool, error) {
	switch state {
	case qemu.VmPowerState_Unknown:
		return "", false, nil
	case qemu.VmPowerState_Running, qemu.VmPowerState_Paused:
		return types.VMStateRunning, true, nil
	case qemu.VmPowerState_Stopped, qemu.VmPowerState_Uninitialized:
		return types.VMStateStopped, true, nil
	default:
		return "", false, fmt.Errorf("unknown vm power state: %s", state)
	}
}

func microVMRowState(state microvmmanager.VmPowerState) (types.MicroVMState, bool, error) {
	switch state {
	case microvmmanager.VmPowerState_Unknown:
		return "", false, nil
	case microvmmanager.VmPowerState_Running, microvmmanager.VmPowerState_Paused:
		return types.MicroVMStateRunning, true, nil
	case microvmmanager.VmPowerState_Stopped, microvmmanager.VmPowerState_Uninitialized:
		return types.MicroVMStateStopped, true, nil
	default:
		return "", false, fmt.Errorf("unknown microvm power state: %s", state)
	}
}

func containerRowState(state containermanager.ContainerPowerState) (types.ContainerState, bool, error) {
	switch state {
	case containermanager.ContainerPowerState_Unknown:
		return "", false, nil
	case containermanager.ContainerPowerState_Running, containermanager.ContainerPowerState_Paused:
		return types.ContainerStateRunning, true, nil
	case containermanager.ContainerPowerState_Stopped:
		return types.ContainerStateStopped, true, nil
	default:
		return "", false, fmt.Errorf("unknown container power state: %s", state)
	}
}
