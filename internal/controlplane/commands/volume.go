package commands

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type Volume struct {
	Volume               *repositories.Volume
	Pool                 *repositories.Pool
	AttachedInstanceName *string
}

type CreateVolumeCommand struct {
	ID        uuid.UUID
	Name      string
	Serial    string
	Pool      string
	Node      string
	SizeBytes uint64
	Content   repositories.VolumeContent
}

type CreateVolumeResult struct {
	ID uuid.UUID
}

func handleCreateVolume(ctx context.Context, command CreateVolumeCommand) (CreateVolumeResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return CreateVolumeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", command.ID))

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	poolID, err := identifierCache.PoolID(ctx, command.Pool)
	if err != nil {
		return CreateVolumeResult{}, fmt.Errorf("getting pool id: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, poolID)
	if err != nil {
		return CreateVolumeResult{}, fmt.Errorf("pool not found: %w", err)
	}

	if pool.GetStatus() != repositories.PoolStatusReady {
		return CreateVolumeResult{}, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("pool %q is not ready", pool.GetName()))
	}

	nodeID, err := resolveVolumeNode(ctx, dbContext, identifierCache, pool, command.Node)
	if err != nil {
		return CreateVolumeResult{}, err
	}

	volume := repositories.NewVolume(
		command.ID,
		command.Name,
		command.Serial,
		pool.GetID(),
		nodeID,
		command.SizeBytes,
		command.Content,
	)
	dbContext.Volumes().Insert(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return CreateVolumeResult{}, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileVolume(ctx, volume.GetID())

	return CreateVolumeResult{ID: volume.GetID()}, nil
}

func resolveVolumeNode(
	ctx context.Context,
	dbContext db.Context,
	identifierCache services.IdentifierLookup,
	pool *repositories.Pool,
	nodeIdentifier string,
) (*uuid.UUID, error) {
	switch pool.GetScope() {
	case repositories.PoolScopeDistributed:
		if nodeIdentifier != "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("a node is only valid for volumes in node-local pools, pool %q is distributed", pool.GetName()))
		}

		return nil, nil

	case repositories.PoolScopeNodeLocal:
		if nodeIdentifier != "" {
			nodeID, err := identifierCache.NodeID(ctx, nodeIdentifier)
			if err != nil {
				return nil, fmt.Errorf("getting node id: %w", err)
			}

			return pointer.To(nodeID), nil
		}

		nodes, err := dbContext.Nodes().List(ctx, repositories.NewNodeFilter())
		if err != nil {
			return nil, fmt.Errorf("listing nodes: %w", err)
		}

		switch len(nodes) {
		case 0:
			return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the cluster has no node to place a node-local volume on"))

		case 1:
			return pointer.To(nodes[0].GetID()), nil

		default:
			return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the cluster has more than one node, a volume in a node-local pool needs a node"))
		}

	default:
		return nil, fmt.Errorf("unknown pool scope: %s", pool.GetScope())
	}
}

type DeleteVolumeCommand struct {
	Identifier string
}

type DeleteVolumeResult struct{}

func handleDeleteVolume(ctx context.Context, command DeleteVolumeCommand) (DeleteVolumeResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return DeleteVolumeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.VolumeID(ctx, command.Identifier)
	if err != nil {
		return DeleteVolumeResult{}, fmt.Errorf("getting volume id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", id))

	volume, err := dbContext.Volumes().Find(ctx, id)
	if err != nil {
		return DeleteVolumeResult{}, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetAttachedInstanceID() != nil {
		return DeleteVolumeResult{}, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("volume %q is attached, detach it first", volume.GetName()))
	}

	volume.SetStatus(repositories.VolumeStatusDeleting)
	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteVolumeResult{}, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileVolume(ctx, volume.GetID())

	return DeleteVolumeResult{}, nil
}

type AttachVolumeCommand struct {
	Volume      string
	Instance    string
	Destination string
}

type AttachVolumeResult struct{}

func handleAttachVolume(ctx context.Context, command AttachVolumeCommand) (AttachVolumeResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	volumeID, err := identifierCache.VolumeID(ctx, command.Volume)
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("getting volume id: %w", err)
	}

	instanceID, err := identifierCache.InstanceID(ctx, command.Instance)
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeID).With("instance_id", instanceID))

	volume, err := dbContext.Volumes().Find(ctx, volumeID)
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetStatus() != repositories.VolumeStatusReady {
		return AttachVolumeResult{}, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("volume %q is not ready", volume.GetName()))
	}

	if volume.GetAttachedInstanceID() != nil {
		return AttachVolumeResult{}, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("volume %q is already attached", volume.GetName()))
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("instance not found: %w", err)
	}

	if instance.GetDesiredState() != repositories.InstanceStateStopped {
		return AttachVolumeResult{}, connect.NewError(connect.CodeFailedPrecondition, errors.New("volumes can only be attached while the instance's desired state is stopped"))
	}

	err = checkAttachCompatibility(ctx, dbContext, volume, instance, command.Destination)
	if err != nil {
		return AttachVolumeResult{}, err
	}

	volume.SetAttachedInstanceID(pointer.To(instanceID))

	if command.Destination != "" {
		volume.SetDestination(pointer.To(command.Destination))
	}

	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return AttachVolumeResult{}, nil
}

func checkAttachCompatibility(
	ctx context.Context,
	dbContext db.Context,
	volume *repositories.Volume,
	instance *repositories.Instance,
	destination string,
) error {
	switch volume.GetContent() {
	case repositories.VolumeContentBlock:
		if instance.GetKind() == repositories.InstanceKindContainer {
			return fmt.Errorf("a block volume cannot be attached to a container, use a filesystem volume")
		}

		if destination != "" {
			return fmt.Errorf("a destination is only valid for filesystem volumes attached to containers")
		}

	case repositories.VolumeContentFilesystem:
		if instance.GetKind() != repositories.InstanceKindContainer {
			return fmt.Errorf("a filesystem volume can only be attached to a container, use a block volume")
		}

		if destination == "" {
			return fmt.Errorf("a destination is required when attaching a filesystem volume to a container")
		}

	default:
		return fmt.Errorf("unknown volume content: %s", volume.GetContent())
	}

	pool, err := dbContext.Pools().Find(ctx, volume.GetPoolID())
	if err != nil {
		return fmt.Errorf("getting pool: %w", err)
	}

	switch pool.GetScope() {
	case repositories.PoolScopeDistributed:
		return nil

	case repositories.PoolScopeNodeLocal:
		if volume.GetNodeID() == nil {
			return fmt.Errorf("volume %q is in a nodelocal pool but has no node", volume.GetName())
		}

		if *volume.GetNodeID() != instance.GetNodeID() {
			return fmt.Errorf("volume %q lives on a different node than the instance", volume.GetName())
		}

		return nil

	default:
		return fmt.Errorf("unknown pool scope: %s", pool.GetScope())
	}
}

type DetachVolumeCommand struct {
	Volume string
}

type DetachVolumeResult struct{}

func handleDetachVolume(ctx context.Context, command DetachVolumeCommand) (DetachVolumeResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return DetachVolumeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	volumeID, err := identifierCache.VolumeID(ctx, command.Volume)
	if err != nil {
		return DetachVolumeResult{}, fmt.Errorf("getting volume id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeID))

	volume, err := dbContext.Volumes().Find(ctx, volumeID)
	if err != nil {
		return DetachVolumeResult{}, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetAttachedInstanceID() == nil {
		return DetachVolumeResult{}, nil
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(*volume.GetAttachedInstanceID()))
	if err != nil {
		return DetachVolumeResult{}, fmt.Errorf("getting attached instance: %w", err)
	}

	if instance.GetDesiredState() != repositories.InstanceStateStopped {
		return DetachVolumeResult{}, connect.NewError(connect.CodeFailedPrecondition, errors.New("volumes can only be detached while the instance's desired state is stopped"))
	}

	volume.SetAttachedInstanceID(nil)
	volume.SetDestination(nil)
	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DetachVolumeResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return DetachVolumeResult{}, nil
}

type ListVolumesCommand struct{}

type ListVolumesResult struct {
	Volumes []Volume
}

func handleListVolumes(ctx context.Context, _ ListVolumesCommand) (ListVolumesResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return ListVolumesResult{}, fmt.Errorf("creating db context: %w", err)
	}

	volumes, err := dbContext.Volumes().List(ctx, repositories.NewVolumeFilter())
	if err != nil {
		return ListVolumesResult{}, fmt.Errorf("getting volumes: %w", err)
	}

	pools, err := dbContext.Pools().List(ctx, repositories.NewPoolFilter())
	if err != nil {
		return ListVolumesResult{}, fmt.Errorf("getting pools: %w", err)
	}

	poolsByID := make(map[uuid.UUID]*repositories.Pool, len(pools))
	for _, pool := range pools {
		poolsByID[pool.GetID()] = pool
	}

	result := make([]Volume, 0, len(volumes))
	for _, volume := range volumes {
		pool, ok := poolsByID[volume.GetPoolID()]
		if !ok {
			return ListVolumesResult{}, fmt.Errorf("pool %s of volume %s not found", volume.GetPoolID(), volume.GetID())
		}

		instanceName, err := attachedInstanceName(ctx, dbContext, volume)
		if err != nil {
			return ListVolumesResult{}, err
		}

		result = append(result, Volume{Volume: volume, Pool: pool, AttachedInstanceName: instanceName})
	}

	return ListVolumesResult{Volumes: result}, nil
}

type InspectVolumeCommand struct {
	Identifier string
}

type InspectVolumeResult struct {
	Volume Volume
}

func handleInspectVolume(ctx context.Context, command InspectVolumeCommand) (InspectVolumeResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return InspectVolumeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.VolumeID(ctx, command.Identifier)
	if err != nil {
		return InspectVolumeResult{}, fmt.Errorf("getting volume id: %w", err)
	}

	volume, err := dbContext.Volumes().Find(ctx, id)
	if err != nil {
		return InspectVolumeResult{}, fmt.Errorf("volume not found: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, volume.GetPoolID())
	if err != nil {
		return InspectVolumeResult{}, fmt.Errorf("getting pool of volume %s: %w", volume.GetID(), err)
	}

	instanceName, err := attachedInstanceName(ctx, dbContext, volume)
	if err != nil {
		return InspectVolumeResult{}, err
	}

	return InspectVolumeResult{Volume: Volume{Volume: volume, Pool: pool, AttachedInstanceName: instanceName}}, nil
}

func attachedInstanceName(ctx context.Context, dbContext db.Context, volume *repositories.Volume) (*string, error) {
	if volume.GetAttachedInstanceID() == nil {
		return nil, nil
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(*volume.GetAttachedInstanceID()))
	if err != nil {
		return nil, fmt.Errorf("getting attached instance of volume %s: %w", volume.GetID(), err)
	}

	return pointer.To(instance.GetName()), nil
}
