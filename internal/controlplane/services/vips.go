package services

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"context"
	"errors"
	"fmt"

	"github.com/The127/ioc"
)

type VipNotAttachableError struct {
	Reason string
}

func (e VipNotAttachableError) Error() string {
	return e.Reason
}

func ResolveVip(ctx context.Context, dp *ioc.DependencyProvider, dbContext db.Context, identifier string) (*repositories.IPAddress, error) {
	identifierCache := ioc.GetDependency[IdentifierLookup](dp)

	id, err := identifierCache.VipID(ctx, identifier)
	if err != nil {
		return nil, fmt.Errorf("getting vip id: %w", err)
	}

	vip, err := dbContext.IPAddresses().Find(ctx, id)
	if errors.Is(err, repositories.ErrIPAddressNotFound) {
		return nil, repositories.ErrVipNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("getting vip: %w", err)
	}

	if vip.GetKind() != repositories.IPAddressKindFloating {
		return nil, repositories.ErrVipNotFound
	}

	return vip, nil
}

func AttachVipToInstance(ctx context.Context, dp *ioc.DependencyProvider, dbContext db.Context, vip *repositories.IPAddress, instance *repositories.Instance, take bool) (bool, error) {
	if vip.GetNetworkID() == nil {
		return false, VipNotAttachableError{Reason: fmt.Sprintf("vip %q is external, attaching external vips is not supported yet", *vip.GetName())}
	}

	if instance.GetKind() == repositories.InstanceKindContainer {
		return false, VipNotAttachableError{Reason: "vips cannot be attached to containers yet, a container cannot configure the address itself and beanstack does not apply it live"}
	}

	if instance.GetReservationStatus() != repositories.ReservationStatusPlaced {
		return false, VipNotAttachableError{Reason: fmt.Sprintf("instance %q is not placed yet, wait for its creation to finish", instance.GetName())}
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(instance.GetID()).WithNetworkID(*vip.GetNetworkID()))
	if errors.Is(err, repositories.ErrNetworkAdapterNotFound) {
		return false, VipNotAttachableError{Reason: fmt.Sprintf("instance %q has no adapter on the vip's network", instance.GetName())}
	}

	if err != nil {
		return false, fmt.Errorf("getting instance adapter: %w", err)
	}

	targetID := adapter.GetID()
	oldDesired := vip.GetDesiredNetworkAdapterID()

	taken := oldDesired != nil && *oldDesired != targetID
	if taken && !take {
		return false, VipNotAttachableError{Reason: fmt.Sprintf("vip %q is attached to another instance, use take to move it", *vip.GetName())}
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

func DetachVipFromInstance(ctx context.Context, dp *ioc.DependencyProvider, dbContext db.Context, vip *repositories.IPAddress, instance *repositories.Instance) error {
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

func bumpAdapterConfigVersion(dbContext db.Context, adapter *repositories.NetworkAdapter) {
	adapter.SetConfigVersion(adapter.GetConfigVersion() + 1)
	dbContext.NetworkAdapters().Update(adapter)
}
