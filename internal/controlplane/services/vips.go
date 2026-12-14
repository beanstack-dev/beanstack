package services

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"context"
	"errors"
	"fmt"

	"github.com/The127/ioc"
)

func ResolveVip(ctx context.Context, dp *ioc.DependencyProvider, dbContext db.Context, identifier string) (*models.IPAddress, error) {
	identifierCache := ioc.GetDependency[IdentifierLookup](dp)

	id, err := identifierCache.VipID(ctx, identifier)
	if err != nil {
		return nil, fmt.Errorf("getting vip id: %w", err)
	}

	vip, err := dbContext.IPAddresses().Find(ctx, id)
	if errors.Is(err, models.ErrIPAddressNotFound) {
		return nil, models.ErrVipNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("getting vip: %w", err)
	}

	if vip.GetKind() != models.IPAddressKindFloating {
		return nil, models.ErrVipNotFound
	}

	return vip, nil
}

func AttachVipToInstance(ctx context.Context, dp *ioc.DependencyProvider, dbContext db.Context, vip *models.IPAddress, instance *models.Instance, take bool) (bool, error) {
	if vip.GetNetworkID() == nil {
		return false, fmt.Errorf("vip %q: %w", *vip.GetName(), models.ErrExternalVipNotAttachable)
	}

	if instance.GetKind() == models.InstanceKindContainer {
		return false, models.ErrVipOnContainer
	}

	if instance.GetReservationStatus() != models.ReservationStatusPlaced {
		return false, fmt.Errorf("instance %q: %w", instance.GetName(), models.ErrInstanceNotPlaced)
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instance.GetID()).WithNetworkID(*vip.GetNetworkID()))
	if errors.Is(err, models.ErrNetworkAdapterNotFound) {
		return false, fmt.Errorf("instance %q: %w", instance.GetName(), models.ErrInstanceHasNoAdapterOnVipNetwork)
	}

	if err != nil {
		return false, fmt.Errorf("getting instance adapter: %w", err)
	}

	targetID := adapter.GetID()
	oldDesired := vip.GetDesiredNetworkAdapterID()

	taken := oldDesired != nil && *oldDesired != targetID
	if taken && !take {
		return false, fmt.Errorf("vip %q: %w", *vip.GetName(), models.ErrVipHeldByAnotherInstance)
	}

	if oldDesired == nil || *oldDesired != targetID {
		vip.SetDesiredNetworkAdapterID(&targetID)
		dbContext.IPAddresses().Update(vip)

		bumpAdapterConfigVersion(dbContext, adapter)

		if oldDesired != nil {
			oldAdapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithID(*oldDesired))
			if err != nil {
				return false, fmt.Errorf("getting displaced holder adapter: %w", err)
			}

			bumpAdapterConfigVersion(dbContext, oldAdapter)
		}

		err = dbContext.SaveChanges(ctx)
		if err != nil {
			return false, fmt.Errorf("saving changes: %w", err)
		}
	}

	rec := ioc.GetDependency[reconciler.Reconciler](dp)

	err = rec.ConvergeVip(ctx, vip.GetID())
	if err != nil {
		return false, fmt.Errorf("vip %q attach is recorded but not yet realized, convergence will be retried: %w", *vip.GetName(), err)
	}

	return taken, nil
}

func DetachVipFromInstance(ctx context.Context, dp *ioc.DependencyProvider, dbContext db.Context, vip *models.IPAddress, instance *models.Instance) error {
	desired := vip.GetDesiredNetworkAdapterID()

	holderID := desired
	if holderID == nil {
		holderID = vip.GetNetworkAdapterID()
	}

	if holderID == nil {
		return nil
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithID(*holderID))
	if err != nil {
		return fmt.Errorf("getting holder adapter: %w", err)
	}

	if adapter.GetInstanceID() != instance.GetID() {
		return nil
	}

	if desired != nil {
		vip.SetDesiredNetworkAdapterID(nil)
		dbContext.IPAddresses().Update(vip)

		bumpAdapterConfigVersion(dbContext, adapter)

		err = dbContext.SaveChanges(ctx)
		if err != nil {
			return fmt.Errorf("saving changes: %w", err)
		}
	}

	rec := ioc.GetDependency[reconciler.Reconciler](dp)

	err = rec.ConvergeVip(ctx, vip.GetID())
	if err != nil {
		return fmt.Errorf("vip %q detach is recorded but not yet realized, convergence will be retried: %w", *vip.GetName(), err)
	}

	return nil
}

func bumpAdapterConfigVersion(dbContext db.Context, adapter *models.NetworkAdapter) {
	adapter.SetConfigVersion(adapter.GetConfigVersion() + 1)
	dbContext.NetworkAdapters().Update(adapter)
}
