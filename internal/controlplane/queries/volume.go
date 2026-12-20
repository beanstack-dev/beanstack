package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/utils/pointer"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type VolumeHandlers struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewVolumeHandlers(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *VolumeHandlers {
	return &VolumeHandlers{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

type Volume struct {
	Volume               *models.Volume
	Pool                 *models.Pool
	AttachedInstanceName *string
}

type ListVolumesQuery struct{}

type ListVolumesResult struct {
	Volumes []Volume
}

func (h *VolumeHandlers) HandleListVolumes(ctx context.Context, _ ListVolumesQuery) (ListVolumesResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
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

	poolsByID := make(map[uuid.UUID]*models.Pool, len(pools))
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

type InspectVolumeQuery struct {
	Identifier string
}

type InspectVolumeResult struct {
	Volume Volume
}

func (h *VolumeHandlers) HandleInspectVolume(ctx context.Context, query InspectVolumeQuery) (InspectVolumeResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return InspectVolumeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	id, err := h.identifierLookup.VolumeID(ctx, query.Identifier)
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

func attachedInstanceName(ctx context.Context, dbContext db.Context, volume *models.Volume) (*string, error) {
	if volume.GetAttachedInstanceID() == nil {
		return nil, nil
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(*volume.GetAttachedInstanceID()))
	if err != nil {
		return nil, fmt.Errorf("getting attached instance of volume %s: %w", volume.GetID(), err)
	}

	return pointer.To(instance.GetName()), nil
}
