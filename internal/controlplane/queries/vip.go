package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type Vip struct {
	IPAddress        *models.IPAddress
	HolderInstanceID *uuid.UUID
}

type ListVipsQuery struct{}

type ListVipsResult struct {
	Vips []Vip
}

func HandleListVips(ctx context.Context, _ ListVipsQuery) (ListVipsResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return ListVipsResult{}, fmt.Errorf("creating db context: %w", err)
	}

	addresses, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().WithKind(models.IPAddressKindFloating))
	if err != nil {
		return ListVipsResult{}, fmt.Errorf("listing vips: %w", err)
	}

	vips := make([]Vip, 0, len(addresses))
	for _, address := range addresses {
		holder, err := holderInstanceIDOf(ctx, dbContext, address)
		if err != nil {
			return ListVipsResult{}, err
		}

		vips = append(vips, Vip{IPAddress: address, HolderInstanceID: holder})
	}

	return ListVipsResult{Vips: vips}, nil
}

type InspectVipQuery struct {
	Identifier string
}

type InspectVipResult struct {
	Vip Vip
}

func HandleInspectVip(ctx context.Context, query InspectVipQuery) (InspectVipResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return InspectVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	address, err := services.ResolveVip(ctx, scope, dbContext, query.Identifier)
	if err != nil {
		return InspectVipResult{}, err
	}

	holder, err := holderInstanceIDOf(ctx, dbContext, address)
	if err != nil {
		return InspectVipResult{}, err
	}

	return InspectVipResult{Vip: Vip{IPAddress: address, HolderInstanceID: holder}}, nil
}

func holderInstanceIDOf(ctx context.Context, dbContext db.Context, vip *models.IPAddress) (*uuid.UUID, error) {
	if vip.GetDesiredNetworkAdapterID() == nil {
		return nil, nil
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithID(*vip.GetDesiredNetworkAdapterID()))
	if err != nil {
		return nil, fmt.Errorf("getting holder adapter: %w", err)
	}

	holder := adapter.GetInstanceID()

	return &holder, nil
}
