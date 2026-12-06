package reconciler

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/hub"
	"beanstack/internal/controlplane/pooldriver"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/volumedriver"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/lock"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/The127/ioc"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"gopkg.in/yaml.v3"
)

type reconcilerMode string

const (
	ModeLeader  reconcilerMode = "leader"
	ModeReplica reconcilerMode = "replica"
)

const containerCpuPeriodUs = 100000

const detachedWriteTimeout = 15 * time.Second

type Reconciler interface {
	CreateInstance(id uuid.UUID)
	ModifyInstance(id uuid.UUID)
	ReconcilePool(id uuid.UUID)
	ReconcileVolume(id uuid.UUID)
	ReconcileNetwork(id uuid.UUID)
	PushInstanceNetworks(ctx context.Context, instance *repositories.Instance) error
	ConvergeVip(ctx context.Context, vipId uuid.UUID) error
	SetMode(mode reconcilerMode)
	UpdateReconciliationState(ctx context.Context, instance *repositories.Instance) error
	UpdateCurrentState(ctx context.Context, instance *repositories.Instance, state repositories.InstanceState) error
}

type reconciler struct {
	dbFactory db.Factory
	dp        *ioc.DependencyProvider
	mode      reconcilerMode

	mu           sync.Mutex
	pickUpCancel context.CancelFunc

	instanceLocks *lock.Manager
	poolLocks     *lock.Manager
	volumeLocks   *lock.Manager
	networkLocks  *lock.Manager
	vipLocks      *lock.Manager
}

func New(
	dbFactory db.Factory,
	dp *ioc.DependencyProvider,
) Reconciler {
	return &reconciler{
		dbFactory:     dbFactory,
		dp:            dp,
		mode:          ModeReplica,
		instanceLocks: lock.NewManager(),
		poolLocks:     lock.NewManager(),
		volumeLocks:   lock.NewManager(),
		networkLocks:  lock.NewManager(),
		vipLocks:      lock.NewManager(),
	}
}

func (r *reconciler) SetMode(mode reconcilerMode) {
	logging.Logger.Infof("setting reconciler mode to %s", mode)

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.mode == mode {
		return
	}

	r.mode = mode

	if mode == ModeLeader {
		if r.pickUpCancel != nil {
			logging.Logger.Panic("pick up cancel already set")
		}

		ctx, cancel := context.WithCancel(context.Background())
		r.pickUpCancel = cancel

		go r.runPickupMissedReconciliationLoop(ctx)
	} else {
		if r.pickUpCancel == nil {
			return
		}

		r.pickUpCancel()
		r.pickUpCancel = nil
	}
}

func (r *reconciler) runPickupMissedReconciliationLoop(ctx context.Context) {
	for {
		logging.FromContext(ctx).Info("picking up missed reconciliations...")

		err := r.pickupMissedReconciliations(ctx)
		if err != nil {
			logging.FromContext(ctx).Errorf("pickup missed reconciliations failed: %v", err)
		}

		err = r.pollInstancePowerStates(ctx)
		if err != nil {
			logging.FromContext(ctx).Errorf("polling instance power states failed: %v", err)
		}

		select {
		case <-time.After(time.Minute):
			continue
		case <-ctx.Done():
			return
		}
	}
}

func (r *reconciler) pickupMissedReconciliations(ctx context.Context) error {
	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	missedReconciliations, err := dbContext.InstanceReconciliationStates().ListMissedReconciliations(ctx)
	if err != nil {
		return fmt.Errorf("getting missed reconciliations: %w", err)
	}

	for _, missedReconciliation := range missedReconciliations {
		if ctx.Err() != nil {
			return nil
		}

		instanceId := missedReconciliation.GetInstanceId()

		instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(instanceId))
		if err != nil {
			logging.FromContext(ctx).Errorf("getting instance %s for missed reconciliation: %v", instanceId, err)
			continue
		}

		go func() {
			var err error
			if instance.GetReservationStatus() == repositories.ReservationStatusConfirmed {
				err = r.createInstance(ctx, instanceId)
			} else {
				err = r.modifyInstance(ctx, instanceId)
			}

			if err != nil {
				logging.FromContext(ctx).Errorf("picking up missed reconciliation for instance %s failed: %v", instanceId, err)
			}
		}()
	}

	dispatched, err := dbContext.Instances().List(ctx, repositories.NewInstanceFilter().WithReservationStatus(repositories.ReservationStatusDispatched))
	if err != nil {
		return fmt.Errorf("listing dispatched instances: %w", err)
	}

	for _, instance := range dispatched {
		if ctx.Err() != nil {
			return nil
		}

		err := r.pollInstancePlacement(ctx, instance)
		if err != nil {
			logging.FromContext(ctx).Errorf("polling placement status for instance %s failed: %v", instance.GetId(), err)
		}
	}

	unreconciledPools, err := dbContext.Pools().List(ctx, repositories.NewPoolFilter().WithStatuses([]repositories.PoolStatus{
		repositories.PoolStatusPending,
		repositories.PoolStatusDeleting,
	}))
	if err != nil {
		return fmt.Errorf("listing unreconciled pools: %w", err)
	}

	for _, pool := range unreconciledPools {
		if ctx.Err() != nil {
			return nil
		}

		poolId := pool.GetId()
		go func() {
			err := r.reconcilePool(ctx, poolId)
			if err != nil {
				logging.FromContext(ctx).Errorf("picking up unreconciled pool %s failed: %v", poolId, err)
			}
		}()
	}

	unreconciledVolumes, err := dbContext.Volumes().List(ctx, repositories.NewVolumeFilter().WithStatuses([]repositories.VolumeStatus{
		repositories.VolumeStatusPending,
		repositories.VolumeStatusDeleting,
	}))
	if err != nil {
		return fmt.Errorf("listing unreconciled volumes: %w", err)
	}

	for _, volume := range unreconciledVolumes {
		if ctx.Err() != nil {
			return nil
		}

		volumeId := volume.GetId()
		go func() {
			err := r.reconcileVolume(ctx, volumeId)
			if err != nil {
				logging.FromContext(ctx).Errorf("picking up unreconciled volume %s failed: %v", volumeId, err)
			}
		}()
	}

	unreconciledNetworks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter().WithStatuses([]repositories.NetworkStatus{
		repositories.NetworkStatusPending,
	}))
	if err != nil {
		return fmt.Errorf("listing unreconciled networks: %w", err)
	}

	for _, network := range unreconciledNetworks {
		if ctx.Err() != nil {
			return nil
		}

		networkId := network.GetId()
		go func() {
			err := r.reconcileNetwork(ctx, networkId)
			if err != nil {
				logging.FromContext(ctx).Errorf("picking up unreconciled network %s failed: %v", networkId, err)
			}
		}()
	}

	divergedVips, err := dbContext.IpAddresses().List(ctx, repositories.NewIpAddressFilter().
		WithKind(repositories.IpAddressKindFloating).
		WithDiverged())
	if err != nil {
		return fmt.Errorf("listing diverged vips: %w", err)
	}

	for _, vip := range divergedVips {
		if ctx.Err() != nil {
			return nil
		}

		vipId := vip.GetId()
		go func() {
			err := r.ConvergeVip(ctx, vipId)
			if err != nil {
				logging.FromContext(ctx).Errorf("converging diverged vip %s failed: %v", vipId, err)
			}
		}()
	}

	return nil
}

func initModeProtoOf(mode repositories.InitMode) (types.InitMode, error) {
	switch mode {
	case repositories.InitModeImage:
		return types.InitMode_InitImage, nil

	case repositories.InitModeBeanstack:
		return types.InitMode_InitBeanstack, nil

	default:
		return 0, fmt.Errorf("unknown init mode: %s", mode)
	}
}

func (r *reconciler) pollInstancePlacement(ctx context.Context, instance *repositories.Instance) error {
	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithId(instance.GetNodeId()))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	var (
		placementStatus agent.VmPlacementStatus
		placementError  *string
	)

	switch instance.GetKind() {
	case repositories.InstanceKindVm:
		vmClient := agent.NewVmServiceClient(conn)

		resp, err := vmClient.GetVM(ctx, &agent.GetVMRequest{
			VmId: instance.GetId().String(),
		})
		if err != nil {
			return fmt.Errorf("calling agent to get vm: %w", err)
		}

		placementStatus = resp.GetPlacementStatus()
		placementError = resp.PlacementError

	case repositories.InstanceKindMicroVM:
		microVmClient := agent.NewMicroVmServiceClient(conn)

		resp, err := microVmClient.GetMicroVM(ctx, &agent.GetMicroVMRequest{
			MicroVmId: instance.GetId().String(),
		})
		if err != nil {
			return fmt.Errorf("calling agent to get microvm: %w", err)
		}

		placementStatus = resp.GetPlacementStatus()
		placementError = resp.PlacementError

	case repositories.InstanceKindContainer:
		containerClient := agent.NewContainerServiceClient(conn)

		resp, err := containerClient.GetContainer(ctx, &agent.GetContainerRequest{
			ContainerId: instance.GetId().String(),
		})
		if err != nil {
			return fmt.Errorf("calling agent to get container: %w", err)
		}

		placementStatus = resp.GetPlacementStatus()
		placementError = resp.PlacementError

	default:
		return fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	switch placementStatus {
	case agent.VmPlacementStatus_Placed:
		err = r.PushInstanceNetworks(ctx, instance)
		if err != nil {
			return fmt.Errorf("pushing network config to the instance's node: %w", err)
		}

		instance.SetReservationStatus(repositories.ReservationStatusPlaced)

	case agent.VmPlacementStatus_Failed:
		instance.SetReservationStatus(repositories.ReservationStatusFailed)
		instance.SetReservationError(placementError)

	default:
		return nil
	}

	return r.UpdateReconciliationState(ctx, instance)
}

func (r *reconciler) PushInstanceNetworks(ctx context.Context, instance *repositories.Instance) error {
	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceId(instance.GetId()))
	if err != nil {
		return fmt.Errorf("listing network adapters: %w", err)
	}

	for _, adapter := range adapters {
		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
		if err != nil {
			return fmt.Errorf("getting network %s: %w", adapter.GetNetworkId(), err)
		}

		dnsMode, err := dnsModeProtoOf(network.GetDnsMode())
		if err != nil {
			return err
		}

		err = r.updateNetworkOnNode(ctx, dbContext, instance.GetNodeId(), network, dnsMode)
		if err != nil {
			return fmt.Errorf("network %s on node %s: %w", network.GetId(), instance.GetNodeId(), err)
		}
	}

	return nil
}

func (r *reconciler) ConvergeVip(ctx context.Context, vipId uuid.UUID) error {
	r.vipLocks.Lock(vipId)
	defer r.vipLocks.Unlock(vipId)

	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	vip, err := dbContext.IpAddresses().Find(ctx, vipId)
	if err != nil {
		return fmt.Errorf("getting vip %s: %w", vipId, err)
	}

	desired := vip.GetDesiredNetworkAdapterId()
	current := vip.GetNetworkAdapterId()

	if current != nil && (desired == nil || *current != *desired) {
		err = r.updateAdapterOnNode(ctx, dbContext, *current)
		if err != nil {
			return r.recordVipError(ctx, dbContext, vip, err)
		}
	}

	if desired != nil {
		err = r.updateAdapterOnNode(ctx, dbContext, *desired)
		if err != nil {
			return r.recordVipError(ctx, dbContext, vip, err)
		}
	}

	vip.SetNetworkAdapterId(desired)
	vip.SetStatusError(nil)
	dbContext.IpAddresses().Update(vip)

	writeCtx, cancel := detachedWriteContext(ctx)
	defer cancel()

	err = dbContext.SaveChanges(writeCtx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func detachedWriteContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), detachedWriteTimeout)
}

func callerAbandoned(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	code := status.Code(err)

	return code == codes.Canceled || code == codes.DeadlineExceeded
}

func (r *reconciler) recordVipError(ctx context.Context, dbContext db.Context, vip *repositories.IpAddress, updateErr error) error {
	if callerAbandoned(updateErr) {
		logging.FromContext(ctx).Infof("vip %s convergence abandoned by its caller: %v", vip.GetId(), updateErr)
		return updateErr
	}

	vip.SetStatusError(pointer.To(updateErr.Error()))
	dbContext.IpAddresses().Update(vip)

	writeCtx, cancel := detachedWriteContext(ctx)
	defer cancel()

	err := dbContext.SaveChanges(writeCtx)
	if err != nil {
		logging.FromContext(ctx).Errorf("recording vip %s error failed: %v", vip.GetId(), err)
	}

	return updateErr
}

func (r *reconciler) dialNode(node *repositories.Node) (*grpc.ClientConn, error) {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](r.dp)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, err
	}

	return conn, nil
}

func (r *reconciler) updateAdapterOnNode(ctx context.Context, dbContext db.Context, adapterId uuid.UUID) error {
	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithId(adapterId))
	if err != nil {
		return fmt.Errorf("getting adapter %s: %w", adapterId, err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(adapter.GetInstanceId()))
	if err != nil {
		return fmt.Errorf("getting instance of adapter %s: %w", adapterId, err)
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithId(instance.GetNodeId()))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	addresses, err := AdapterAddresses(ctx, dbContext, adapter)
	if err != nil {
		return err
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	nodeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	networkClient := agent.NewNetworkServiceClient(conn)

	_, err = networkClient.UpdateAdapter(nodeCtx, &agent.UpdateAdapterRequest{
		AdapterId:         adapter.GetId().String(),
		FixedAddresses:    addresses.Fixed,
		FloatingAddresses: addresses.Floating,
		ConfigVersion:     uint64(adapter.GetConfigVersion()), //nolint:gosec // Config versions start at 1 and only grow.
	})
	if err != nil {
		return fmt.Errorf("updating adapter on node: %w", err)
	}

	return nil
}

func (r *reconciler) pollInstancePowerStates(ctx context.Context) error {
	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	placed, err := dbContext.Instances().List(ctx, repositories.NewInstanceFilter().WithReservationStatus(repositories.ReservationStatusPlaced))
	if err != nil {
		return fmt.Errorf("listing placed instances: %w", err)
	}

	instancesByNode := make(map[uuid.UUID][]*repositories.Instance)

	for _, instance := range placed {
		nodeId := instance.GetNodeId()
		instancesByNode[nodeId] = append(instancesByNode[nodeId], instance)
	}

	for nodeId, instances := range instancesByNode {
		if ctx.Err() != nil {
			return nil
		}

		nodeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		err = r.pollNodePowerStates(nodeCtx, dbContext, nodeId, instances)

		cancel()

		if err != nil {
			logging.FromContext(ctx).Errorf("polling power states on node %s failed: %v", nodeId, err)
		}
	}

	return nil
}

func (r *reconciler) pollNodePowerStates(ctx context.Context, dbContext db.Context, nodeId uuid.UUID, instances []*repositories.Instance) error {
	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithId(nodeId))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	nodeClient := agent.NewNodeServiceClient(conn)

	resp, err := nodeClient.ListInstanceStates(ctx, &agent.ListInstanceStatesRequest{})
	if err != nil {
		return fmt.Errorf("listing instance states on node: %w", err)
	}

	statesById := make(map[uuid.UUID]agent.InstanceState, len(resp.GetStates()))
	for _, entry := range resp.GetStates() {
		instanceId, err := uuid.Parse(entry.GetInstanceId())
		if err != nil {
			logging.FromContext(ctx).Errorf("parsing instance id %q reported by node %s failed: %v", entry.GetInstanceId(), nodeId, err)
			continue
		}

		statesById[instanceId] = entry.GetState()
	}

	for _, instance := range instances {
		if ctx.Err() != nil {
			return nil
		}

		agentState, ok := statesById[instance.GetId()]
		if !ok {
			logging.FromContext(ctx).Errorf("instance %s is placed on node %s but the agent does not report it", instance.GetId(), nodeId)
			continue
		}

		currentState, err := mapAgentInstanceState(agentState)
		if err != nil {
			logging.FromContext(ctx).Errorf("mapping power state for instance %s failed: %v", instance.GetId(), err)
			continue
		}

		err = r.UpdateCurrentState(ctx, instance, currentState)
		if err != nil {
			logging.FromContext(ctx).Errorf("updating current state for instance %s failed: %v", instance.GetId(), err)
			continue
		}
	}

	return nil
}

func mapAgentInstanceState(state agent.InstanceState) (repositories.InstanceState, error) {
	switch state {
	case agent.InstanceState_Unknown:
		return repositories.InstanceStateUnknown, nil
	case agent.InstanceState_Running:
		return repositories.InstanceStateRunning, nil
	case agent.InstanceState_Stopped:
		return repositories.InstanceStateStopped, nil
	default:
		return "", fmt.Errorf("unknown instance state: %s", state)
	}
}

func (r *reconciler) CreateInstance(id uuid.UUID) {
	r.mu.Lock()
	mode := r.mode
	r.mu.Unlock()

	go func() {
		ctx := context.TODO()

		var err error

		switch mode {
		case ModeLeader:
			err = r.createInstance(ctx, id)

		case ModeReplica:
			err = r.forwardCreateCallToLeader(ctx, id)

		default:
			err = fmt.Errorf("unsupported reconciler mode: %s", mode)
		}

		if err != nil {
			// TODO: proper error handling
			logging.FromContext(ctx).Errorf("creating instance %s failed: %v", id, err)
		}
	}()
}

func (r *reconciler) ModifyInstance(id uuid.UUID) {
	r.mu.Lock()
	mode := r.mode
	r.mu.Unlock()

	go func() {
		ctx := context.TODO()

		var err error

		switch mode {
		case ModeLeader:
			err = r.modifyInstance(ctx, id)

		case ModeReplica:
			err = r.forwardModifyCallToLeader(ctx, id)

		default:
			err = fmt.Errorf("unsupported reconciler mode: %s", mode)
		}

		if err != nil {
			// TODO: proper error handling
			logging.FromContext(ctx).Errorf("modifying instance %s failed: %v", id, err)
		}
	}()
}

func (r *reconciler) ReconcilePool(id uuid.UUID) {
	r.mu.Lock()
	mode := r.mode
	r.mu.Unlock()

	go func() {
		ctx := context.TODO()

		var err error

		switch mode {
		case ModeLeader:
			err = r.reconcilePool(ctx, id)

		case ModeReplica:
			err = r.forwardReconcilePoolToLeader(ctx, id)

		default:
			err = fmt.Errorf("unsupported reconciler mode: %s", mode)
		}

		if err != nil {
			logging.FromContext(ctx).Errorf("reconciling pool %s failed: %v", id, err)
		}
	}()
}

func (r *reconciler) reconcilePool(ctx context.Context, id uuid.UUID) error {
	err := r.poolLocks.TryLock(id)
	if err != nil {
		logging.FromContext(ctx).Infof("pool %s is already being reconciled, retrying later", id)
		return nil
	}
	defer r.poolLocks.Unlock(id)

	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting pool: %w", err)
	}

	driver, err := pooldriver.Get(pool)
	if err != nil {
		return err
	}

	switch pool.GetStatus() {
	case repositories.PoolStatusPending:
		err = driver.Create(ctx, pool)
		if err != nil {
			return r.recordPoolError(ctx, dbContext, pool, err)
		}

		pool.SetStatus(repositories.PoolStatusReady)
		pool.SetStatusError(nil)
		dbContext.Pools().Update(pool)

	case repositories.PoolStatusDeleting:
		err = driver.Delete(ctx, pool)
		if err != nil {
			return r.recordPoolError(ctx, dbContext, pool, err)
		}

		dbContext.Pools().Delete(pool)

	case repositories.PoolStatusReady:
		return nil

	default:
		return fmt.Errorf("unknown pool status: %s", pool.GetStatus())
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func (r *reconciler) recordPoolError(ctx context.Context, dbContext db.Context, pool *repositories.Pool, driverErr error) error {
	pool.SetStatusError(pointer.To(driverErr.Error()))
	dbContext.Pools().Update(pool)

	err := dbContext.SaveChanges(ctx)
	if err != nil {
		logging.FromContext(ctx).Errorf("recording pool %s error failed: %v", pool.GetId(), err)
	}

	return driverErr
}

func (r *reconciler) ReconcileVolume(id uuid.UUID) {
	r.mu.Lock()
	mode := r.mode
	r.mu.Unlock()

	go func() {
		ctx := context.TODO()

		var err error

		switch mode {
		case ModeLeader:
			err = r.reconcileVolume(ctx, id)

		case ModeReplica:
			err = r.forwardReconcileVolumeToLeader(ctx, id)

		default:
			err = fmt.Errorf("unsupported reconciler mode: %s", mode)
		}

		if err != nil {
			logging.FromContext(ctx).Errorf("reconciling volume %s failed: %v", id, err)
		}
	}()
}

func (r *reconciler) reconcileVolume(ctx context.Context, id uuid.UUID) error {
	err := r.volumeLocks.TryLock(id)
	if err != nil {
		logging.FromContext(ctx).Infof("volume %s is already being reconciled, retrying later", id)
		return nil
	}
	defer r.volumeLocks.Unlock(id)

	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	volume, err := dbContext.Volumes().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting volume: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, volume.GetPoolId())
	if err != nil {
		return fmt.Errorf("getting pool: %w", err)
	}

	driver, err := volumedriver.Get(r.dp, pool)
	if err != nil {
		return err
	}

	switch volume.GetStatus() {
	case repositories.VolumeStatusPending:
		err = driver.Create(ctx, volume, pool)
		if err != nil {
			return r.recordVolumeError(ctx, dbContext, volume, err)
		}

		volume.SetStatus(repositories.VolumeStatusReady)
		volume.SetStatusError(nil)
		dbContext.Volumes().Update(volume)

	case repositories.VolumeStatusDeleting:
		err = driver.Delete(ctx, volume, pool)
		if err != nil {
			return r.recordVolumeError(ctx, dbContext, volume, err)
		}

		dbContext.Volumes().Delete(volume)

	case repositories.VolumeStatusReady:
		return nil

	default:
		return fmt.Errorf("unknown volume status: %s", volume.GetStatus())
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func (r *reconciler) ReconcileNetwork(id uuid.UUID) {
	r.mu.Lock()
	mode := r.mode
	r.mu.Unlock()

	go func() {
		ctx := context.TODO()

		var err error

		switch mode {
		case ModeLeader:
			err = r.reconcileNetwork(ctx, id)

		case ModeReplica:
			err = r.forwardReconcileNetworkToLeader(ctx, id)

		default:
			err = fmt.Errorf("unsupported reconciler mode: %s", mode)
		}

		if err != nil {
			logging.FromContext(ctx).Errorf("reconciling network %s failed: %v", id, err)
		}
	}()
}

func (r *reconciler) reconcileNetwork(ctx context.Context, id uuid.UUID) error {
	err := r.networkLocks.TryLock(id)
	if err != nil {
		logging.FromContext(ctx).Infof("network %s is already being reconciled, retrying later", id)
		return nil
	}
	defer r.networkLocks.Unlock(id)

	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	network, err := dbContext.Networks().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting network: %w", err)
	}

	switch network.GetStatus() {
	case repositories.NetworkStatusReady:
		return nil

	case repositories.NetworkStatusPending:
		nodeIds, err := r.realizingNodes(ctx, dbContext, id)
		if err != nil {
			return err
		}

		dnsMode, err := dnsModeProtoOf(network.GetDnsMode())
		if err != nil {
			return err
		}

		for _, nodeId := range nodeIds {
			err = r.updateNetworkOnNode(ctx, dbContext, nodeId, network, dnsMode)
			if err != nil {
				return r.recordNetworkError(ctx, dbContext, network, fmt.Errorf("node %s: %w", nodeId, err))
			}
		}

		network.SetStatus(repositories.NetworkStatusReady)
		network.SetStatusError(nil)
		dbContext.Networks().Update(network)

	default:
		return fmt.Errorf("unknown network status: %s", network.GetStatus())
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func (r *reconciler) realizingNodes(ctx context.Context, dbContext db.Context, networkId uuid.UUID) ([]uuid.UUID, error) {
	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithNetworkId(networkId))
	if err != nil {
		return nil, fmt.Errorf("listing network adapters: %w", err)
	}

	seen := make(map[uuid.UUID]bool, len(adapters))

	var nodeIds []uuid.UUID

	for _, adapter := range adapters {
		instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(adapter.GetInstanceId()))
		if err != nil {
			return nil, fmt.Errorf("getting instance %s: %w", adapter.GetInstanceId(), err)
		}

		if seen[instance.GetNodeId()] {
			continue
		}

		seen[instance.GetNodeId()] = true
		nodeIds = append(nodeIds, instance.GetNodeId())
	}

	return nodeIds, nil
}

func (r *reconciler) updateNetworkOnNode(ctx context.Context, dbContext db.Context, nodeId uuid.UUID, network *repositories.Network, dnsMode types.DnsMode) error {
	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithId(nodeId))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	nodeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	networkClient := agent.NewNetworkServiceClient(conn)

	_, err = networkClient.UpdateNetwork(nodeCtx, &agent.UpdateNetworkRequest{
		NetworkId:      network.GetId().String(),
		DnsMode:        dnsMode,
		DnsNameservers: network.GetDnsNameservers(),
		ConfigVersion:  uint64(network.GetVersion().(int)), //nolint:gosec // Versions start at 1 and only grow.
	})
	if err != nil {
		return fmt.Errorf("updating network on node: %w", err)
	}

	return nil
}

func (r *reconciler) recordNetworkError(ctx context.Context, dbContext db.Context, network *repositories.Network, updateErr error) error {
	network.SetStatusError(pointer.To(updateErr.Error()))
	dbContext.Networks().Update(network)

	err := dbContext.SaveChanges(ctx)
	if err != nil {
		logging.FromContext(ctx).Errorf("recording network %s error failed: %v", network.GetId(), err)
	}

	return updateErr
}

func (r *reconciler) forwardReconcileNetworkToLeader(ctx context.Context, id uuid.UUID) error {
	peer := ioc.GetDependency[*hub.Peer](r.dp)

	_, err := peer.ForwardReconcileNetworkToLeader(ctx, hub.ForwardReconcileNetworkToLeaderMessage{
		Id: id,
	})
	if err != nil {
		return fmt.Errorf("forwarding reconcile network to leader: %w", err)
	}

	return nil
}

func (r *reconciler) recordVolumeError(ctx context.Context, dbContext db.Context, volume *repositories.Volume, driverErr error) error {
	volume.SetStatusError(pointer.To(driverErr.Error()))
	dbContext.Volumes().Update(volume)

	err := dbContext.SaveChanges(ctx)
	if err != nil {
		logging.FromContext(ctx).Errorf("recording volume %s error failed: %v", volume.GetId(), err)
	}

	return driverErr
}

func (r *reconciler) forwardReconcileVolumeToLeader(ctx context.Context, id uuid.UUID) error {
	peer := ioc.GetDependency[*hub.Peer](r.dp)

	_, err := peer.ForwardReconcileVolumeToLeader(ctx, hub.ForwardReconcileVolumeToLeaderMessage{
		Id: id,
	})
	if err != nil {
		return fmt.Errorf("forwarding reconcile volume to leader: %w", err)
	}

	return nil
}

func (r *reconciler) forwardReconcilePoolToLeader(ctx context.Context, id uuid.UUID) error {
	peer := ioc.GetDependency[*hub.Peer](r.dp)

	_, err := peer.ForwardReconcilePoolToLeader(ctx, hub.ForwardReconcilePoolToLeaderMessage{
		Id: id,
	})
	if err != nil {
		return fmt.Errorf("forwarding reconcile pool to leader: %w", err)
	}

	return nil
}

func ipamModeProtoOf(mode repositories.IpamMode) (types.IpamMode, error) {
	switch mode {
	case repositories.IpamModeAuto:
		return types.IpamMode_IpamAuto, nil

	case repositories.IpamModeManual:
		return types.IpamMode_IpamManual, nil

	case repositories.IpamModeUnmanaged:
		return types.IpamMode_IpamUnmanaged, nil

	default:
		return 0, fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func withLocalHostname(meta string, hostname string) (string, error) {
	parsed := map[string]any{}
	if meta != "" {
		err := yaml.Unmarshal([]byte(meta), &parsed)
		if err != nil {
			return "", fmt.Errorf("parsing cloud-init meta-data: %w", err)
		}

		if parsed == nil {
			parsed = map[string]any{}
		}
	}

	if _, ok := parsed["local-hostname"]; ok {
		return meta, nil
	}

	parsed["local-hostname"] = hostname

	result, err := yaml.Marshal(parsed)
	if err != nil {
		return "", fmt.Errorf("serializing cloud-init meta-data: %w", err)
	}

	return string(result), nil
}

func cloudInitIsEmpty(vendor string, meta string, user string, network string) bool {
	return vendor == "" && meta == "" && user == "" && network == ""
}

func dnsModeProtoOf(mode repositories.DnsMode) (types.DnsMode, error) {
	switch mode {
	case repositories.DnsModeDefault:
		return types.DnsMode_DnsDefault, nil

	case repositories.DnsModeNone:
		return types.DnsMode_DnsNone, nil

	case repositories.DnsModeCustom:
		return types.DnsMode_DnsCustom, nil

	default:
		return 0, fmt.Errorf("unknown dns mode: %s", mode)
	}
}

type AdapterAddressSet struct {
	Fixed    []string
	Floating []string
}

func AdapterAddresses(ctx context.Context, dbContext db.Context, adapter *repositories.NetworkAdapter) (AdapterAddressSet, error) {
	set := AdapterAddressSet{}

	fixed, err := dbContext.IpAddresses().List(ctx, repositories.NewIpAddressFilter().
		WithNetworkAdapterId(adapter.GetId()).
		WithKind(repositories.IpAddressKindFixed))
	if err != nil {
		return set, fmt.Errorf("listing fixed addresses of network adapter %s: %w", adapter.GetId(), err)
	}

	floating, err := dbContext.IpAddresses().List(ctx, repositories.NewIpAddressFilter().
		WithDesiredNetworkAdapterId(adapter.GetId()).
		WithKind(repositories.IpAddressKindFloating))
	if err != nil {
		return set, fmt.Errorf("listing floating addresses of network adapter %s: %w", adapter.GetId(), err)
	}

	set.Fixed = make([]string, 0, len(fixed))
	for _, ipAddress := range fixed {
		set.Fixed = append(set.Fixed, ipAddress.GetAddress())
	}

	set.Floating = make([]string, 0, len(floating))
	for _, ipAddress := range floating {
		set.Floating = append(set.Floating, ipAddress.GetAddress())
	}

	return set, nil
}

func (r *reconciler) buildVmNetworkInfo(ctx context.Context, dbContext db.Context, adapter *repositories.NetworkAdapter) (*types.VmNetworkInfo, error) {
	network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
	if err != nil {
		return nil, fmt.Errorf("getting network: %w", err)
	}

	addresses, err := AdapterAddresses(ctx, dbContext, adapter)
	if err != nil {
		return nil, err
	}

	ipamMode, err := ipamModeProtoOf(network.GetIpamMode())
	if err != nil {
		return nil, err
	}

	dnsMode, err := dnsModeProtoOf(network.GetDnsMode())
	if err != nil {
		return nil, err
	}

	networkInfo := &types.VmNetworkInfo{
		AdapterId:            adapter.GetId().String(),
		AdapterConfigVersion: uint64(adapter.GetConfigVersion()), //nolint:gosec // Config versions start at 1 and only grow.
		NetworkId:            network.GetId().String(),
		MacAddress:           adapter.GetMacAddress(),
		NatEnabled:           network.GetNatEnabled(),
		Subnet:               network.GetSubnet(),
		FixedAddresses:       addresses.Fixed,
		FloatingAddresses:    addresses.Floating,
		IpamMode:             ipamMode,
		DnsMode:              dnsMode,
		DnsNameservers:       network.GetDnsNameservers(),
		ConfigVersion:        uint64(network.GetVersion().(int)), //nolint:gosec // Versions start at 1 and only grow.
	}

	switch details := network.GetDetails().(type) {
	case *repositories.VlanDetails:
		networkInfo.Details = &types.VmNetworkInfo_Vlan{
			Vlan: &types.VlanNetworkDetails{VlanId: details.VlanId},
		}

	case *repositories.VxlanVtepDetails:
		networkInfo.Details = &types.VmNetworkInfo_Vxlan{
			Vxlan: &types.VxlanNetworkDetails{Vni: details.Vni},
		}

	case *repositories.VxlanEvpnDetails:
		networkInfo.Details = &types.VmNetworkInfo_Vxlan{
			Vxlan: &types.VxlanNetworkDetails{Vni: details.Vni},
		}

	case *repositories.LocalDetails:
		networkInfo.Details = &types.VmNetworkInfo_Local{
			Local: &types.LocalNetworkDetails{SegmentId: details.SegmentId},
		}

	default:
		return nil, fmt.Errorf("unknown network details type for network %s", network.GetId())
	}

	return networkInfo, nil
}

func (r *reconciler) createInstance(ctx context.Context, id uuid.UUID) error {
	err := r.instanceLocks.TryLock(id)
	if err != nil { // an error here means that we did not get the lock
		// for now we just log and return, later we could queue a pending reconciliation for the instance
		// for now it will just get picked up by the next reconciliation loop
		logging.FromContext(ctx).Infof("instance %s is already being reconciled, retrying later", id)
		return nil
	}
	defer r.instanceLocks.Unlock(id)

	logging.FromContext(ctx).Infof("reconciling instance %s", id)

	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		logging.FromContext(ctx).Panicf("creating db context: %v", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(id))
	if err != nil {
		return fmt.Errorf("getting instance: %w", err)
	}

	startImmediately := instance.GetDesiredState() == repositories.InstanceStateRunning

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceId(id))
	if err != nil {
		return fmt.Errorf("getting network adapters: %w", err)
	}

	networkOrder := instance.GetNetworkOrder()
	networkInfos := make([]*types.VmNetworkInfo, 0, len(adapters))

	for _, networkId := range networkOrder {
		for _, adapter := range adapters {
			if adapter.GetNetworkId() != networkId {
				continue
			}

			networkInfo, err := r.buildVmNetworkInfo(ctx, dbContext, adapter)
			if err != nil {
				return fmt.Errorf("building network info: %w", err)
			}

			networkInfos = append(networkInfos, networkInfo)
		}
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithId(instance.GetNodeId()))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case repositories.InstanceKindVm:
		vmClient := agent.NewVmServiceClient(conn)
		vmDetails := instance.GetDetails().(*repositories.VmDetails)

		image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithId(*instance.GetImageId()))
		if err != nil {
			return fmt.Errorf("image not found: %w", err)
		}

		meta := vmDetails.CloudInitMetaData
		if !cloudInitIsEmpty(vmDetails.CloudInitVendorData, meta, vmDetails.CloudInitUserData, vmDetails.CloudInitNetworkConfig) {
			meta, err = withLocalHostname(meta, instance.GetName())
			if err != nil {
				return err
			}
		}

		_, err = vmClient.CreateVM(ctx, &agent.CreateVMRequest{
			VmId:  instance.GetId().String(),
			Image: image.GetSha256(),
			MachineSpec: &types.MachineSpec{
				CpuCores:  instance.GetCpuCount(),
				RamBytes:  instance.GetRamBytes(),
				DiskBytes: instance.GetDiskBytes(),
			},
			ReadonlyDisk: instance.GetReadonlyDisk(),
			Networks:     networkInfos,
			CloudInit: &types.CloudInitData{
				Vendor:  vmDetails.CloudInitVendorData,
				Meta:    meta,
				User:    vmDetails.CloudInitUserData,
				Network: vmDetails.CloudInitNetworkConfig,
			},
			StartImmediately: startImmediately,
			SerialNumber:     instance.GetSerialNumber(),
		})
		if err != nil {
			return fmt.Errorf("calling agent to reconcile vm: %w", err)
		}

	case repositories.InstanceKindMicroVM:
		microVmClient := agent.NewMicroVmServiceClient(conn)
		microVmDetails := instance.GetDetails().(*repositories.MicoVmDetails)

		image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithId(*instance.GetImageId()))
		if err != nil {
			return fmt.Errorf("rootfs image not found: %w", err)
		}

		kernelImage, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithId(microVmDetails.KernelImageId))
		if err != nil {
			return fmt.Errorf("kernel image not found: %w", err)
		}

		initMode, err := initModeProtoOf(image.GetInitMode())
		if err != nil {
			return err
		}

		meta := microVmDetails.CloudInitMetaData
		if image.GetInitMode() == repositories.InitModeBeanstack ||
			!cloudInitIsEmpty(microVmDetails.CloudInitVendorData, meta, microVmDetails.CloudInitUserData, microVmDetails.CloudInitNetworkConfig) {
			meta, err = withLocalHostname(meta, instance.GetName())
			if err != nil {
				return err
			}
		}

		_, err = microVmClient.CreateMicroVM(ctx, &agent.CreateMicroVMRequest{
			MicroVmId: instance.GetId().String(),
			Image:     image.GetSha256(),
			MachineSpec: &types.MachineSpec{
				CpuCores:  instance.GetCpuCount(),
				RamBytes:  instance.GetRamBytes(),
				DiskBytes: instance.GetDiskBytes(),
			},
			ReadonlyDisk:     instance.GetReadonlyDisk(),
			Networks:         networkInfos,
			Kernel:           kernelImage.GetSha256(),
			StartImmediately: instance.GetDesiredState() == repositories.InstanceStateRunning,
			SerialNumber:     instance.GetSerialNumber(),
			InitMode:         initMode,
			CloudInit: &types.CloudInitData{
				Vendor:  microVmDetails.CloudInitVendorData,
				Meta:    meta,
				User:    microVmDetails.CloudInitUserData,
				Network: microVmDetails.CloudInitNetworkConfig,
			},
			ImageMetadata: pointer.DerefOrZero(image.GetMetadata()),
		})
		if err != nil {
			return fmt.Errorf("calling agent to create microvm: %w", err)
		}

	case repositories.InstanceKindContainer:
		containerClient := agent.NewContainerServiceClient(conn)
		containerDetails := instance.GetDetails().(*repositories.ContainerDetails)

		image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithId(*instance.GetImageId()))
		if err != nil {
			return fmt.Errorf("image not found: %w", err)
		}

		var process *types.ContainerProcess

		if containerDetails.Process != nil {
			var terminal *types.NullableBool
			if containerDetails.Process.Terminal != nil {
				terminal = &types.NullableBool{Value: *containerDetails.Process.Terminal}
			}

			var noNewPrivileges *types.NullableBool
			if containerDetails.Process.NoNewPrivileges != nil {
				noNewPrivileges = &types.NullableBool{Value: *containerDetails.Process.NoNewPrivileges}
			}

			process = &types.ContainerProcess{
				Args:            containerDetails.Process.Args,
				Cwd:             containerDetails.Process.Cwd,
				Env:             containerDetails.Process.Env,
				Terminal:        terminal,
				NoNewPrivileges: noNewPrivileges,
			}
		}

		_, err = containerClient.CreateContainer(ctx, &agent.CreateContainerRequest{
			ContainerId:    instance.GetId().String(),
			Image:          image.GetSha256(),
			ImageMetadata:  pointer.DerefOrZero(image.GetMetadata()),
			ReadonlyRootfs: instance.GetReadonlyDisk(),
			ContainerSpec: &types.ContainerSpec{
				CpuQuotaUs:       instance.GetCpuCount() * containerCpuPeriodUs,
				CpuPeriodUs:      containerCpuPeriodUs,
				MemoryLimitBytes: instance.GetRamBytes(),
			},
			Networks:         networkInfos,
			Hostname:         instance.GetName(),
			Process:          process,
			StartImmediately: instance.GetDesiredState() == repositories.InstanceStateRunning,
			SerialNumber:     instance.GetSerialNumber(),
		})
		if err != nil {
			return fmt.Errorf("calling agent to create container: %w", err)
		}

	default:
		return fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	instance.SetReservationStatus(repositories.ReservationStatusDispatched)

	err = r.UpdateReconciliationState(ctx, instance)
	if err != nil {
		return fmt.Errorf("updating instance reconciliation state: %w", err)
	}

	return nil
}

func (r *reconciler) modifyInstance(ctx context.Context, id uuid.UUID) error {
	err := r.instanceLocks.TryLock(id)
	if err != nil { // an error here means that we did not get the lock
		// for now we just log and return, later we could queue a pending reconciliation for the instance
		// for now it will just get picked up by the next reconciliation loop
		logging.FromContext(ctx).Infof("instance %s is already being reconciled, retrying later", id)
		return nil
	}
	defer r.instanceLocks.Unlock(id)

	logging.FromContext(ctx).Infof("reconciling instance %s", id)

	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		logging.FromContext(ctx).Panicf("creating db context: %v", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(id))
	if err != nil {
		return fmt.Errorf("getting instance: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceId(id))
	if err != nil {
		return fmt.Errorf("getting network adapters: %w", err)
	}

	networkOrder := instance.GetNetworkOrder()
	networkInfos := make([]*types.VmNetworkInfo, 0, len(adapters))

	for _, networkId := range networkOrder {
		for _, adapter := range adapters {
			if adapter.GetNetworkId() != networkId {
				continue
			}

			networkInfo, err := r.buildVmNetworkInfo(ctx, dbContext, adapter)
			if err != nil {
				return fmt.Errorf("building network info: %w", err)
			}

			networkInfos = append(networkInfos, networkInfo)
		}
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithId(instance.GetNodeId()))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case repositories.InstanceKindVm:
		vmClient := agent.NewVmServiceClient(conn)
		vmDetails := instance.GetDetails().(*repositories.VmDetails)

		meta := vmDetails.CloudInitMetaData
		if !cloudInitIsEmpty(vmDetails.CloudInitVendorData, meta, vmDetails.CloudInitUserData, vmDetails.CloudInitNetworkConfig) {
			meta, err = withLocalHostname(meta, instance.GetName())
			if err != nil {
				return err
			}
		}

		_, err = vmClient.ModifyVM(ctx, &agent.ModifyVMRequest{
			VmId: instance.GetId().String(),
			MachineSpec: &types.MachineSpec{
				CpuCores:  instance.GetCpuCount(),
				RamBytes:  instance.GetRamBytes(),
				DiskBytes: instance.GetDiskBytes(),
			},
			ReadonlyDisk: instance.GetReadonlyDisk(),
			Networks:     networkInfos,
			CloudInit: &types.CloudInitData{
				Vendor:  vmDetails.CloudInitVendorData,
				Meta:    meta,
				User:    vmDetails.CloudInitUserData,
				Network: vmDetails.CloudInitNetworkConfig,
			},
		})
		if err != nil {
			return fmt.Errorf("calling agent to reconcile vm: %w", err)
		}

	case repositories.InstanceKindContainer:
		containerClient := agent.NewContainerServiceClient(conn)

		_, err = containerClient.ModifyContainer(ctx, &agent.ModifyContainerRequest{
			ContainerId: instance.GetId().String(),
			ContainerSpec: &types.ContainerSpec{
				CpuQuotaUs:       instance.GetCpuCount() * containerCpuPeriodUs,
				CpuPeriodUs:      containerCpuPeriodUs,
				MemoryLimitBytes: instance.GetRamBytes(),
			},
			Networks: networkInfos,
		})
		if err != nil {
			return fmt.Errorf("calling agent to modify container: %w", err)
		}

	default:
		return fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	err = r.UpdateReconciliationState(ctx, instance)
	if err != nil {
		return fmt.Errorf("updating instance reconciliation state: %w", err)
	}

	return nil
}

func (r *reconciler) UpdateReconciliationState(ctx context.Context, instance *repositories.Instance) error {
	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	reconciledVersion := instance.GetVersion()
	if instance.HasChanges() {
		reconciledVersion = instance.NextVersion()
	}

	instanceReconciliationStateFilter := repositories.NewInstanceReconciliationStateFilter().WithInstanceId(instance.GetId())

	instanceReconciliationState, err := dbContext.InstanceReconciliationStates().FirstOrNil(ctx, instanceReconciliationStateFilter)
	if err != nil {
		return fmt.Errorf("getting instance reconciliation state: %w", err)
	}

	if instanceReconciliationState == nil {
		instanceReconciliationState = repositories.NewInstanceReconciliationState(
			instance.GetId(),
			reconciledVersion,
		)
	} else {
		instanceReconciliationState.SetLastReconciledVersion(reconciledVersion)
	}

	dbContext.InstanceReconciliationStates().Upsert(instanceReconciliationState)
	dbContext.Instances().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func (r *reconciler) UpdateCurrentState(ctx context.Context, instance *repositories.Instance, state repositories.InstanceState) error {
	if instance.GetCurrentState() == state {
		return nil
	}

	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance.SetCurrentState(state)
	dbContext.Instances().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}

func (r *reconciler) forwardCreateCallToLeader(ctx context.Context, id uuid.UUID) error {
	peer := ioc.GetDependency[*hub.Peer](r.dp)

	_, err := peer.ForwardCreateInstanceToLeader(ctx, hub.ForwardCreateInstanceToLeaderMessage{
		Id: id,
	})
	if err != nil {
		return fmt.Errorf("forwarding create instance to leader: %w", err)
	}

	return nil
}

func (r *reconciler) forwardModifyCallToLeader(ctx context.Context, id uuid.UUID) error {
	peer := ioc.GetDependency[*hub.Peer](r.dp)

	_, err := peer.ForwardModifyInstanceToLeader(ctx, hub.ForwardModifyInstanceToLeaderMessage{
		Id: id,
	})
	if err != nil {
		return fmt.Errorf("forwarding modify instance to leader: %w", err)
	}

	return nil
}
