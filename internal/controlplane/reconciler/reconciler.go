package reconciler

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/hub"
	"beanstack/internal/controlplane/pooldriver"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/volumedriver"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/lock"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

type reconcilerMode string

const (
	ModeLeader  reconcilerMode = "leader"
	ModeReplica reconcilerMode = "replica"
)

const containerCPUPeriodUs = 100000

const detachedWriteTimeout = 15 * time.Second

type Reconciler interface {
	CreateInstance(ctx context.Context, id uuid.UUID)
	ModifyInstance(ctx context.Context, id uuid.UUID)
	ReconcilePool(ctx context.Context, id uuid.UUID)
	ReconcileVolume(ctx context.Context, id uuid.UUID)
	ReconcileNetwork(ctx context.Context, id uuid.UUID)
	PushInstanceNetworks(ctx context.Context, instance *repositories.Instance) error
	ConvergeVip(ctx context.Context, vipID uuid.UUID) error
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

	cephConfigPath string
}

func New(
	dbFactory db.Factory,
	dp *ioc.DependencyProvider,
	cephConfigPath string,
) Reconciler {
	return &reconciler{
		dbFactory:      dbFactory,
		dp:             dp,
		mode:           ModeReplica,
		instanceLocks:  lock.NewManager(),
		poolLocks:      lock.NewManager(),
		volumeLocks:    lock.NewManager(),
		networkLocks:   lock.NewManager(),
		vipLocks:       lock.NewManager(),
		cephConfigPath: cephConfigPath,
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

		instanceID := missedReconciliation.GetInstanceID()

		instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
		if err != nil {
			logging.FromContext(ctx).Errorf("getting instance %s for missed reconciliation: %v", instanceID, err)
			continue
		}

		go func() {
			var err error
			if instance.GetReservationStatus() == repositories.ReservationStatusConfirmed {
				err = r.createInstance(ctx, instanceID)
			} else {
				err = r.modifyInstance(ctx, instanceID)
			}

			if err != nil {
				logging.FromContext(ctx).Errorf("picking up missed reconciliation for instance %s failed: %v", instanceID, err)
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
			logging.FromContext(ctx).Errorf("polling placement status for instance %s failed: %v", instance.GetID(), err)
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

		poolID := pool.GetID()
		go func() {
			err := r.reconcilePool(ctx, poolID)
			if err != nil {
				logging.FromContext(ctx).Errorf("picking up unreconciled pool %s failed: %v", poolID, err)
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

		volumeID := volume.GetID()
		go func() {
			err := r.reconcileVolume(ctx, volumeID)
			if err != nil {
				logging.FromContext(ctx).Errorf("picking up unreconciled volume %s failed: %v", volumeID, err)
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

		networkID := network.GetID()
		go func() {
			err := r.reconcileNetwork(ctx, networkID)
			if err != nil {
				logging.FromContext(ctx).Errorf("picking up unreconciled network %s failed: %v", networkID, err)
			}
		}()
	}

	divergedVips, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().
		WithKind(repositories.IPAddressKindFloating).
		WithDiverged())
	if err != nil {
		return fmt.Errorf("listing diverged vips: %w", err)
	}

	for _, vip := range divergedVips {
		if ctx.Err() != nil {
			return nil
		}

		vipID := vip.GetID()
		go func() {
			err := r.ConvergeVip(ctx, vipID)
			if err != nil {
				logging.FromContext(ctx).Errorf("converging diverged vip %s failed: %v", vipID, err)
			}
		}()
	}

	return nil
}

func initModeProtoOf(mode repositories.InitMode) (types.InitMode, error) {
	switch mode {
	case repositories.InitModeImage:
		return types.InitMode_INIT_MODE_IMAGE, nil

	case repositories.InitModeBeanstack:
		return types.InitMode_INIT_MODE_BEANSTACK, nil

	default:
		return 0, fmt.Errorf("unknown init mode: %s", mode)
	}
}

func (r *reconciler) pollInstancePlacement(ctx context.Context, instance *repositories.Instance) error {
	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(instance.GetNodeID()))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	var (
		placementStatus agent.VmPlacementStatus
		placementError  *string
	)

	switch instance.GetKind() {
	case repositories.InstanceKindVM:
		vmClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		resp, err := vmClient.GetVM(ctx, connect.NewRequest(&agent.GetVMRequest{
			VmId: instance.GetID().String(),
		}))
		if err != nil {
			return fmt.Errorf("calling agent to get vm: %w", err)
		}

		placementStatus = resp.Msg.GetPlacementStatus()
		placementError = resp.Msg.PlacementError

	case repositories.InstanceKindMicroVM:
		microVMClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		resp, err := microVMClient.GetMicroVM(ctx, connect.NewRequest(&agent.GetMicroVMRequest{
			MicroVmId: instance.GetID().String(),
		}))
		if err != nil {
			return fmt.Errorf("calling agent to get microvm: %w", err)
		}

		placementStatus = resp.Msg.GetPlacementStatus()
		placementError = resp.Msg.PlacementError

	case repositories.InstanceKindContainer:
		containerClient := managementconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		resp, err := containerClient.GetContainer(ctx, connect.NewRequest(&agent.GetContainerRequest{
			ContainerId: instance.GetID().String(),
		}))
		if err != nil {
			return fmt.Errorf("calling agent to get container: %w", err)
		}

		placementStatus = resp.Msg.GetPlacementStatus()
		placementError = resp.Msg.PlacementError

	default:
		return fmt.Errorf("unsupported instance kind: %s", instance.GetKind())
	}

	switch placementStatus {
	case agent.VmPlacementStatus_VM_PLACEMENT_STATUS_PLACED:
		err = r.PushInstanceNetworks(ctx, instance)
		if err != nil {
			return fmt.Errorf("pushing network config to the instance's node: %w", err)
		}

		instance.SetReservationStatus(repositories.ReservationStatusPlaced)

	case agent.VmPlacementStatus_VM_PLACEMENT_STATUS_FAILED:
		instance.SetReservationStatus(repositories.ReservationStatusFailed)
		instance.SetReservationError(placementError)

	case agent.VmPlacementStatus_VM_PLACEMENT_STATUS_PENDING:
		return nil

	default:
		return fmt.Errorf("unknown placement status: %s", placementStatus)
	}

	return r.UpdateReconciliationState(ctx, instance)
}

func (r *reconciler) PushInstanceNetworks(ctx context.Context, instance *repositories.Instance) error {
	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instance.GetID()))
	if err != nil {
		return fmt.Errorf("listing network adapters: %w", err)
	}

	for _, adapter := range adapters {
		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
		if err != nil {
			return fmt.Errorf("getting network %s: %w", adapter.GetNetworkID(), err)
		}

		dnsMode, err := dnsModeProtoOf(network.GetDNSMode())
		if err != nil {
			return err
		}

		err = r.updateNetworkOnNode(ctx, dbContext, instance.GetNodeID(), network, dnsMode)
		if err != nil {
			return fmt.Errorf("network %s on node %s: %w", network.GetID(), instance.GetNodeID(), err)
		}
	}

	return nil
}

func (r *reconciler) ConvergeVip(ctx context.Context, vipID uuid.UUID) error {
	r.vipLocks.Lock(vipID)
	defer r.vipLocks.Unlock(vipID)

	dbContext, err := r.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	vip, err := dbContext.IPAddresses().Find(ctx, vipID)
	if err != nil {
		return fmt.Errorf("getting vip %s: %w", vipID, err)
	}

	desired := vip.GetDesiredNetworkAdapterID()
	current := vip.GetNetworkAdapterID()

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

	vip.SetNetworkAdapterID(desired)
	vip.SetStatusError(nil)
	dbContext.IPAddresses().Update(vip)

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

	code := connect.CodeOf(err)

	return code == connect.CodeCanceled || code == connect.CodeDeadlineExceeded
}

func (r *reconciler) recordVipError(ctx context.Context, dbContext db.Context, vip *repositories.IPAddress, updateErr error) error {
	if callerAbandoned(updateErr) {
		logging.FromContext(ctx).Infof("vip %s convergence abandoned by its caller: %v", vip.GetID(), updateErr)
		return updateErr
	}

	vip.SetStatusError(pointer.To(updateErr.Error()))
	dbContext.IPAddresses().Update(vip)

	writeCtx, cancel := detachedWriteContext(ctx)
	defer cancel()

	err := dbContext.SaveChanges(writeCtx)
	if err != nil {
		logging.FromContext(ctx).Errorf("recording vip %s error failed: %v", vip.GetID(), err)
	}

	return updateErr
}

func (r *reconciler) dialNode(node *repositories.Node) (*network.ConnectConn, error) {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](r.dp)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return nil, err
	}

	return conn, nil
}

func (r *reconciler) updateAdapterOnNode(ctx context.Context, dbContext db.Context, adapterID uuid.UUID) error {
	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithID(adapterID))
	if err != nil {
		return fmt.Errorf("getting adapter %s: %w", adapterID, err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(adapter.GetInstanceID()))
	if err != nil {
		return fmt.Errorf("getting instance of adapter %s: %w", adapterID, err)
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(instance.GetNodeID()))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	addresses, err := AdapterAddresses(ctx, dbContext, adapter)
	if err != nil {
		return err
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	nodeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	networkClient := managementconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = networkClient.UpdateAdapter(nodeCtx, connect.NewRequest(&agent.UpdateAdapterRequest{
		AdapterId:         adapter.GetID().String(),
		FixedAddresses:    addresses.Fixed,
		FloatingAddresses: addresses.Floating,
		ConfigVersion:     uint64(adapter.GetConfigVersion()), //nolint:gosec // Config versions start at 1 and only grow.
	}))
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
		nodeID := instance.GetNodeID()
		instancesByNode[nodeID] = append(instancesByNode[nodeID], instance)
	}

	for nodeID, instances := range instancesByNode {
		if ctx.Err() != nil {
			return nil
		}

		nodeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		err = r.pollNodePowerStates(nodeCtx, dbContext, nodeID, instances)

		cancel()

		if err != nil {
			logging.FromContext(ctx).Errorf("polling power states on node %s failed: %v", nodeID, err)
		}
	}

	return nil
}

func (r *reconciler) pollNodePowerStates(ctx context.Context, dbContext db.Context, nodeID uuid.UUID, instances []*repositories.Instance) error {
	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(nodeID))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	nodeClient := managementconnect.NewNodeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	resp, err := nodeClient.ListInstanceStates(ctx, connect.NewRequest(&agent.ListInstanceStatesRequest{}))
	if err != nil {
		return fmt.Errorf("listing instance states on node: %w", err)
	}

	statesByID := make(map[uuid.UUID]agent.InstanceState, len(resp.Msg.GetStates()))
	for _, entry := range resp.Msg.GetStates() {
		instanceID, err := uuid.Parse(entry.GetInstanceId())
		if err != nil {
			logging.FromContext(ctx).Errorf("parsing instance id %q reported by node %s failed: %v", entry.GetInstanceId(), nodeID, err)
			continue
		}

		statesByID[instanceID] = entry.GetState()
	}

	for _, instance := range instances {
		if ctx.Err() != nil {
			return nil
		}

		agentState, ok := statesByID[instance.GetID()]
		if !ok {
			logging.FromContext(ctx).Errorf("instance %s is placed on node %s but the agent does not report it", instance.GetID(), nodeID)
			continue
		}

		currentState, err := mapAgentInstanceState(agentState)
		if err != nil {
			logging.FromContext(ctx).Errorf("mapping power state for instance %s failed: %v", instance.GetID(), err)
			continue
		}

		err = r.UpdateCurrentState(ctx, instance, currentState)
		if err != nil {
			logging.FromContext(ctx).Errorf("updating current state for instance %s failed: %v", instance.GetID(), err)
			continue
		}
	}

	return nil
}

func mapAgentInstanceState(state agent.InstanceState) (repositories.InstanceState, error) {
	switch state {
	case agent.InstanceState_INSTANCE_STATE_UNKNOWN:
		return repositories.InstanceStateUnknown, nil
	case agent.InstanceState_INSTANCE_STATE_RUNNING:
		return repositories.InstanceStateRunning, nil
	case agent.InstanceState_INSTANCE_STATE_STOPPED:
		return repositories.InstanceStateStopped, nil
	default:
		return "", fmt.Errorf("unknown instance state: %s", state)
	}
}

func (r *reconciler) CreateInstance(ctx context.Context, id uuid.UUID) {
	r.mu.Lock()
	mode := r.mode
	r.mu.Unlock()

	go func() {
		ctx := context.WithoutCancel(ctx)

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

func (r *reconciler) ModifyInstance(ctx context.Context, id uuid.UUID) {
	r.mu.Lock()
	mode := r.mode
	r.mu.Unlock()

	go func() {
		ctx := context.WithoutCancel(ctx)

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

func (r *reconciler) ReconcilePool(ctx context.Context, id uuid.UUID) {
	r.mu.Lock()
	mode := r.mode
	r.mu.Unlock()

	go func() {
		ctx := context.WithoutCancel(ctx)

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

	driver, err := pooldriver.Get(pool, r.cephConfigPath)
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
		logging.FromContext(ctx).Errorf("recording pool %s error failed: %v", pool.GetID(), err)
	}

	return driverErr
}

func (r *reconciler) ReconcileVolume(ctx context.Context, id uuid.UUID) {
	r.mu.Lock()
	mode := r.mode
	r.mu.Unlock()

	go func() {
		ctx := context.WithoutCancel(ctx)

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

	pool, err := dbContext.Pools().Find(ctx, volume.GetPoolID())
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

func (r *reconciler) ReconcileNetwork(ctx context.Context, id uuid.UUID) {
	r.mu.Lock()
	mode := r.mode
	r.mu.Unlock()

	go func() {
		ctx := context.WithoutCancel(ctx)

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
		nodeIDs, err := r.realizingNodes(ctx, dbContext, id)
		if err != nil {
			return err
		}

		dnsMode, err := dnsModeProtoOf(network.GetDNSMode())
		if err != nil {
			return err
		}

		for _, nodeID := range nodeIDs {
			err = r.updateNetworkOnNode(ctx, dbContext, nodeID, network, dnsMode)
			if err != nil {
				return r.recordNetworkError(ctx, dbContext, network, fmt.Errorf("node %s: %w", nodeID, err))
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

func (r *reconciler) realizingNodes(ctx context.Context, dbContext db.Context, networkID uuid.UUID) ([]uuid.UUID, error) {
	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithNetworkID(networkID))
	if err != nil {
		return nil, fmt.Errorf("listing network adapters: %w", err)
	}

	seen := make(map[uuid.UUID]bool, len(adapters))

	var nodeIDs []uuid.UUID

	for _, adapter := range adapters {
		instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(adapter.GetInstanceID()))
		if err != nil {
			return nil, fmt.Errorf("getting instance %s: %w", adapter.GetInstanceID(), err)
		}

		if seen[instance.GetNodeID()] {
			continue
		}

		seen[instance.GetNodeID()] = true
		nodeIDs = append(nodeIDs, instance.GetNodeID())
	}

	return nodeIDs, nil
}

func (r *reconciler) updateNetworkOnNode(ctx context.Context, dbContext db.Context, nodeID uuid.UUID, network *repositories.Network, dnsMode types.DnsMode) error {
	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(nodeID))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	nodeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	networkClient := managementconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = networkClient.UpdateNetwork(nodeCtx, connect.NewRequest(&agent.UpdateNetworkRequest{
		NetworkId:      network.GetID().String(),
		DnsMode:        dnsMode,
		DnsNameservers: network.GetDNSNameservers(),
		ConfigVersion:  uint64(network.GetVersion().(int)), //nolint:gosec // Versions start at 1 and only grow.
	}))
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
		logging.FromContext(ctx).Errorf("recording network %s error failed: %v", network.GetID(), err)
	}

	return updateErr
}

func (r *reconciler) forwardReconcileNetworkToLeader(ctx context.Context, id uuid.UUID) error {
	peer := ioc.GetDependency[*hub.Peer](r.dp)

	_, err := peer.ForwardReconcileNetworkToLeader(ctx, hub.ForwardReconcileNetworkToLeaderMessage{
		ID: id,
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
		logging.FromContext(ctx).Errorf("recording volume %s error failed: %v", volume.GetID(), err)
	}

	return driverErr
}

func (r *reconciler) forwardReconcileVolumeToLeader(ctx context.Context, id uuid.UUID) error {
	peer := ioc.GetDependency[*hub.Peer](r.dp)

	_, err := peer.ForwardReconcileVolumeToLeader(ctx, hub.ForwardReconcileVolumeToLeaderMessage{
		ID: id,
	})
	if err != nil {
		return fmt.Errorf("forwarding reconcile volume to leader: %w", err)
	}

	return nil
}

func (r *reconciler) forwardReconcilePoolToLeader(ctx context.Context, id uuid.UUID) error {
	peer := ioc.GetDependency[*hub.Peer](r.dp)

	_, err := peer.ForwardReconcilePoolToLeader(ctx, hub.ForwardReconcilePoolToLeaderMessage{
		ID: id,
	})
	if err != nil {
		return fmt.Errorf("forwarding reconcile pool to leader: %w", err)
	}

	return nil
}

func ipamModeProtoOf(mode repositories.IpamMode) (types.IpamMode, error) {
	switch mode {
	case repositories.IpamModeAuto:
		return types.IpamMode_IPAM_MODE_AUTO, nil

	case repositories.IpamModeManual:
		return types.IpamMode_IPAM_MODE_MANUAL, nil

	case repositories.IpamModeUnmanaged:
		return types.IpamMode_IPAM_MODE_UNMANAGED, nil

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

func dnsModeProtoOf(mode repositories.DNSMode) (types.DnsMode, error) {
	switch mode {
	case repositories.DNSModeDefault:
		return types.DnsMode_DNS_MODE_DEFAULT, nil

	case repositories.DNSModeNone:
		return types.DnsMode_DNS_MODE_NONE, nil

	case repositories.DNSModeCustom:
		return types.DnsMode_DNS_MODE_CUSTOM, nil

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

	fixed, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().
		WithNetworkAdapterID(adapter.GetID()).
		WithKind(repositories.IPAddressKindFixed))
	if err != nil {
		return set, fmt.Errorf("listing fixed addresses of network adapter %s: %w", adapter.GetID(), err)
	}

	floating, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().
		WithDesiredNetworkAdapterID(adapter.GetID()).
		WithKind(repositories.IPAddressKindFloating))
	if err != nil {
		return set, fmt.Errorf("listing floating addresses of network adapter %s: %w", adapter.GetID(), err)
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

func (r *reconciler) buildVMNetworkInfo(ctx context.Context, dbContext db.Context, adapter *repositories.NetworkAdapter) (*types.VmNetworkInfo, error) {
	network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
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

	dnsMode, err := dnsModeProtoOf(network.GetDNSMode())
	if err != nil {
		return nil, err
	}

	networkInfo := &types.VmNetworkInfo{
		AdapterId:            adapter.GetID().String(),
		AdapterConfigVersion: uint64(adapter.GetConfigVersion()), //nolint:gosec // Config versions start at 1 and only grow.
		NetworkId:            network.GetID().String(),
		MacAddress:           adapter.GetMacAddress(),
		NatEnabled:           network.GetNatEnabled(),
		Subnet:               network.GetSubnet(),
		FixedAddresses:       addresses.Fixed,
		FloatingAddresses:    addresses.Floating,
		IpamMode:             ipamMode,
		DnsMode:              dnsMode,
		DnsNameservers:       network.GetDNSNameservers(),
		ConfigVersion:        uint64(network.GetVersion().(int)), //nolint:gosec // Versions start at 1 and only grow.
	}

	switch details := network.GetDetails().(type) {
	case *repositories.VlanDetails:
		networkInfo.Details = &types.VmNetworkInfo_Vlan{
			Vlan: &types.VlanNetworkDetails{VlanId: details.VlanID},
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
			Local: &types.LocalNetworkDetails{SegmentId: details.SegmentID},
		}

	default:
		return nil, fmt.Errorf("unknown network details type for network %s", network.GetID())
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

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(id))
	if err != nil {
		return fmt.Errorf("getting instance: %w", err)
	}

	startImmediately := instance.GetDesiredState() == repositories.InstanceStateRunning

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(id))
	if err != nil {
		return fmt.Errorf("getting network adapters: %w", err)
	}

	networkOrder := instance.GetNetworkOrder()
	networkInfos := make([]*types.VmNetworkInfo, 0, len(adapters))

	for _, networkID := range networkOrder {
		for _, adapter := range adapters {
			if adapter.GetNetworkID() != networkID {
				continue
			}

			networkInfo, err := r.buildVMNetworkInfo(ctx, dbContext, adapter)
			if err != nil {
				return fmt.Errorf("building network info: %w", err)
			}

			networkInfos = append(networkInfos, networkInfo)
		}
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(instance.GetNodeID()))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case repositories.InstanceKindVM:
		vmClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		vmDetails := instance.GetDetails().(*repositories.VMDetails)

		image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithID(*instance.GetImageID()))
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

		_, err = vmClient.CreateVM(ctx, connect.NewRequest(&agent.CreateVMRequest{
			VmId:  instance.GetID().String(),
			Image: image.GetSha256(),
			MachineSpec: &types.MachineSpec{
				CpuCores:  instance.GetCPUCount(),
				RamBytes:  instance.GetRAMBytes(),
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
		}))
		if err != nil {
			return fmt.Errorf("calling agent to reconcile vm: %w", err)
		}

	case repositories.InstanceKindMicroVM:
		microVMClient := managementconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		microVMDetails := instance.GetDetails().(*repositories.MicroVMDetails)

		image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithID(*instance.GetImageID()))
		if err != nil {
			return fmt.Errorf("rootfs image not found: %w", err)
		}

		kernelImage, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithID(microVMDetails.KernelImageID))
		if err != nil {
			return fmt.Errorf("kernel image not found: %w", err)
		}

		initMode, err := initModeProtoOf(image.GetInitMode())
		if err != nil {
			return err
		}

		meta := microVMDetails.CloudInitMetaData
		if image.GetInitMode() == repositories.InitModeBeanstack ||
			!cloudInitIsEmpty(microVMDetails.CloudInitVendorData, meta, microVMDetails.CloudInitUserData, microVMDetails.CloudInitNetworkConfig) {
			meta, err = withLocalHostname(meta, instance.GetName())
			if err != nil {
				return err
			}
		}

		_, err = microVMClient.CreateMicroVM(ctx, connect.NewRequest(&agent.CreateMicroVMRequest{
			MicroVmId: instance.GetID().String(),
			Image:     image.GetSha256(),
			MachineSpec: &types.MachineSpec{
				CpuCores:  instance.GetCPUCount(),
				RamBytes:  instance.GetRAMBytes(),
				DiskBytes: instance.GetDiskBytes(),
			},
			ReadonlyDisk:     instance.GetReadonlyDisk(),
			Networks:         networkInfos,
			Kernel:           kernelImage.GetSha256(),
			StartImmediately: instance.GetDesiredState() == repositories.InstanceStateRunning,
			SerialNumber:     instance.GetSerialNumber(),
			InitMode:         initMode,
			CloudInit: &types.CloudInitData{
				Vendor:  microVMDetails.CloudInitVendorData,
				Meta:    meta,
				User:    microVMDetails.CloudInitUserData,
				Network: microVMDetails.CloudInitNetworkConfig,
			},
			ImageMetadata: pointer.DerefOrZero(image.GetMetadata()),
		}))
		if err != nil {
			return fmt.Errorf("calling agent to create microvm: %w", err)
		}

	case repositories.InstanceKindContainer:
		containerClient := managementconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		containerDetails := instance.GetDetails().(*repositories.ContainerDetails)

		image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithID(*instance.GetImageID()))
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

		_, err = containerClient.CreateContainer(ctx, connect.NewRequest(&agent.CreateContainerRequest{
			ContainerId:    instance.GetID().String(),
			Image:          image.GetSha256(),
			ImageMetadata:  pointer.DerefOrZero(image.GetMetadata()),
			ReadonlyRootfs: instance.GetReadonlyDisk(),
			ContainerSpec: &types.ContainerSpec{
				CpuQuotaUs:       instance.GetCPUCount() * containerCPUPeriodUs,
				CpuPeriodUs:      containerCPUPeriodUs,
				MemoryLimitBytes: instance.GetRAMBytes(),
			},
			Networks:         networkInfos,
			Hostname:         instance.GetName(),
			Process:          process,
			StartImmediately: instance.GetDesiredState() == repositories.InstanceStateRunning,
			SerialNumber:     instance.GetSerialNumber(),
		}))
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

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(id))
	if err != nil {
		return fmt.Errorf("getting instance: %w", err)
	}

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(id))
	if err != nil {
		return fmt.Errorf("getting network adapters: %w", err)
	}

	networkOrder := instance.GetNetworkOrder()
	networkInfos := make([]*types.VmNetworkInfo, 0, len(adapters))

	for _, networkID := range networkOrder {
		for _, adapter := range adapters {
			if adapter.GetNetworkID() != networkID {
				continue
			}

			networkInfo, err := r.buildVMNetworkInfo(ctx, dbContext, adapter)
			if err != nil {
				return fmt.Errorf("building network info: %w", err)
			}

			networkInfos = append(networkInfos, networkInfo)
		}
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(instance.GetNodeID()))
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	conn, err := r.dialNode(node)
	if err != nil {
		return fmt.Errorf("creating client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	switch instance.GetKind() {
	case repositories.InstanceKindVM:
		vmClient := managementconnect.NewVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
		vmDetails := instance.GetDetails().(*repositories.VMDetails)

		meta := vmDetails.CloudInitMetaData
		if !cloudInitIsEmpty(vmDetails.CloudInitVendorData, meta, vmDetails.CloudInitUserData, vmDetails.CloudInitNetworkConfig) {
			meta, err = withLocalHostname(meta, instance.GetName())
			if err != nil {
				return err
			}
		}

		_, err = vmClient.ModifyVM(ctx, connect.NewRequest(&agent.ModifyVMRequest{
			VmId: instance.GetID().String(),
			MachineSpec: &types.MachineSpec{
				CpuCores:  instance.GetCPUCount(),
				RamBytes:  instance.GetRAMBytes(),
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
		}))
		if err != nil {
			return fmt.Errorf("calling agent to reconcile vm: %w", err)
		}

	case repositories.InstanceKindContainer:
		containerClient := managementconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		_, err = containerClient.ModifyContainer(ctx, connect.NewRequest(&agent.ModifyContainerRequest{
			ContainerId: instance.GetID().String(),
			ContainerSpec: &types.ContainerSpec{
				CpuQuotaUs:       instance.GetCPUCount() * containerCPUPeriodUs,
				CpuPeriodUs:      containerCPUPeriodUs,
				MemoryLimitBytes: instance.GetRAMBytes(),
			},
			Networks: networkInfos,
		}))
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

	instanceReconciliationStateFilter := repositories.NewInstanceReconciliationStateFilter().WithInstanceID(instance.GetID())

	instanceReconciliationState, err := dbContext.InstanceReconciliationStates().FirstOrNil(ctx, instanceReconciliationStateFilter)
	if err != nil {
		return fmt.Errorf("getting instance reconciliation state: %w", err)
	}

	if instanceReconciliationState == nil {
		instanceReconciliationState = repositories.NewInstanceReconciliationState(
			instance.GetID(),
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
		ID: id,
	})
	if err != nil {
		return fmt.Errorf("forwarding create instance to leader: %w", err)
	}

	return nil
}

func (r *reconciler) forwardModifyCallToLeader(ctx context.Context, id uuid.UUID) error {
	peer := ioc.GetDependency[*hub.Peer](r.dp)

	_, err := peer.ForwardModifyInstanceToLeader(ctx, hub.ForwardModifyInstanceToLeaderMessage{
		ID: id,
	})
	if err != nil {
		return fmt.Errorf("forwarding modify instance to leader: %w", err)
	}

	return nil
}
