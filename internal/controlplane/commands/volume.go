package commands

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type CreateVolumeCommand struct {
	ID        uuid.UUID
	Name      string
	Serial    string
	Pool      string
	Node      string
	SizeBytes uint64
	Content   models.VolumeContent
}

type CreateVolumeResult struct {
	ID uuid.UUID
}

type CreateVolumeHandler struct {
	dbFactory        db.Factory
	reconciler       reconciler.Reconciler
	identifierLookup services.IdentifierLookup
}

func NewCreateVolumeHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, identifierLookup services.IdentifierLookup) *CreateVolumeHandler {
	return &CreateVolumeHandler{
		dbFactory:        dbFactory,
		reconciler:       reconciler,
		identifierLookup: identifierLookup,
	}
}

func (h *CreateVolumeHandler) Handle(ctx context.Context, command CreateVolumeCommand) (CreateVolumeResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return CreateVolumeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", command.ID))

	poolID, err := h.identifierLookup.PoolID(ctx, command.Pool)
	if err != nil {
		return CreateVolumeResult{}, fmt.Errorf("getting pool id: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, poolID)
	if err != nil {
		return CreateVolumeResult{}, fmt.Errorf("pool not found: %w", err)
	}

	if pool.GetStatus() != models.PoolStatusReady {
		return CreateVolumeResult{}, fmt.Errorf("pool %q: %w", pool.GetName(), models.ErrPoolNotReady)
	}

	nodeID, err := resolveVolumeNode(ctx, dbContext, h.identifierLookup, pool, command.Node)
	if err != nil {
		return CreateVolumeResult{}, err
	}

	volume := models.NewVolume(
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

	h.reconciler.ReconcileVolume(ctx, volume.GetID())

	return CreateVolumeResult{ID: volume.GetID()}, nil
}

func resolveVolumeNode(
	ctx context.Context,
	dbContext db.Context,
	identifierCache services.IdentifierLookup,
	pool *models.Pool,
	nodeIdentifier string,
) (*uuid.UUID, error) {
	switch pool.GetScope() {
	case models.PoolScopeDistributed:
		if nodeIdentifier != "" {
			return nil, fmt.Errorf("pool %q is distributed: %w", pool.GetName(), models.ErrVolumeNodeOnlyForNodeLocalPools)
		}

		return nil, nil

	case models.PoolScopeNodeLocal:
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
			return nil, models.ErrNoNodeForNodeLocalVolume

		case 1:
			return pointer.To(nodes[0].GetID()), nil

		default:
			return nil, models.ErrNodeLocalVolumeNeedsNode
		}

	default:
		return nil, fmt.Errorf("unknown pool scope: %s", pool.GetScope())
	}
}

type DeleteVolumeCommand struct {
	Identifier string
}

type DeleteVolumeResult struct{}

type DeleteVolumeHandler struct {
	dbFactory        db.Factory
	reconciler       reconciler.Reconciler
	identifierLookup services.IdentifierLookup
}

func NewDeleteVolumeHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, identifierLookup services.IdentifierLookup) *DeleteVolumeHandler {
	return &DeleteVolumeHandler{
		dbFactory:        dbFactory,
		reconciler:       reconciler,
		identifierLookup: identifierLookup,
	}
}

func (h *DeleteVolumeHandler) Handle(ctx context.Context, command DeleteVolumeCommand) (DeleteVolumeResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return DeleteVolumeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	id, err := h.identifierLookup.VolumeID(ctx, command.Identifier)
	if err != nil {
		return DeleteVolumeResult{}, fmt.Errorf("getting volume id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", id))

	volume, err := dbContext.Volumes().Find(ctx, id)
	if err != nil {
		return DeleteVolumeResult{}, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetAttachedInstanceID() != nil {
		return DeleteVolumeResult{}, fmt.Errorf("volume %q: %w", volume.GetName(), models.ErrVolumeAttached)
	}

	volume.SetStatus(models.VolumeStatusDeleting)
	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteVolumeResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.reconciler.ReconcileVolume(ctx, volume.GetID())

	return DeleteVolumeResult{}, nil
}

type AttachVolumeCommand struct {
	Volume      string
	Instance    string
	Destination string
}

type AttachVolumeResult struct{}

type AttachVolumeHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewAttachVolumeHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *AttachVolumeHandler {
	return &AttachVolumeHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *AttachVolumeHandler) Handle(ctx context.Context, command AttachVolumeCommand) (AttachVolumeResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	volumeID, err := h.identifierLookup.VolumeID(ctx, command.Volume)
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("getting volume id: %w", err)
	}

	instanceID, err := h.identifierLookup.InstanceID(ctx, command.Instance)
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("getting instance id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeID).With("instance_id", instanceID))

	volume, err := dbContext.Volumes().Find(ctx, volumeID)
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("volume not found: %w", err)
	}

	if volume.GetStatus() != models.VolumeStatusReady {
		return AttachVolumeResult{}, fmt.Errorf("volume %q: %w", volume.GetName(), models.ErrVolumeNotReady)
	}

	if volume.GetAttachedInstanceID() != nil {
		return AttachVolumeResult{}, fmt.Errorf("volume %q: %w", volume.GetName(), models.ErrVolumeAlreadyAttached)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return AttachVolumeResult{}, fmt.Errorf("instance not found: %w", err)
	}

	if instance.GetDesiredState() != models.InstanceStateStopped {
		return AttachVolumeResult{}, models.ErrVolumeAttachNeedsStoppedInstance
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
	volume *models.Volume,
	instance *models.Instance,
	destination string,
) error {
	switch volume.GetContent() {
	case models.VolumeContentBlock:
		if instance.GetKind() == models.InstanceKindContainer {
			return models.ErrBlockVolumeOnContainer
		}

		if destination != "" {
			return models.ErrVolumeDestinationNotAllowed
		}

	case models.VolumeContentFilesystem:
		if instance.GetKind() != models.InstanceKindContainer {
			return models.ErrFilesystemVolumeOnVM
		}

		if destination == "" {
			return models.ErrVolumeDestinationRequired
		}

	default:
		return fmt.Errorf("unknown volume content: %s", volume.GetContent())
	}

	pool, err := dbContext.Pools().Find(ctx, volume.GetPoolID())
	if err != nil {
		return fmt.Errorf("getting pool: %w", err)
	}

	switch pool.GetScope() {
	case models.PoolScopeDistributed:
		return nil

	case models.PoolScopeNodeLocal:
		if volume.GetNodeID() == nil {
			return fmt.Errorf("volume %q is in a nodelocal pool but has no node", volume.GetName())
		}

		if *volume.GetNodeID() != instance.GetNodeID() {
			return fmt.Errorf("volume %q: %w", volume.GetName(), models.ErrVolumeOnDifferentNode)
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

type DetachVolumeHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewDetachVolumeHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *DetachVolumeHandler {
	return &DetachVolumeHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *DetachVolumeHandler) Handle(ctx context.Context, command DetachVolumeCommand) (DetachVolumeResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return DetachVolumeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	volumeID, err := h.identifierLookup.VolumeID(ctx, command.Volume)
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

	if instance.GetDesiredState() != models.InstanceStateStopped {
		return DetachVolumeResult{}, models.ErrVolumeDetachNeedsStoppedInstance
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
