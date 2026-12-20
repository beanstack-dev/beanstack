package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"context"
	"fmt"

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

type ListVipsHandler struct {
	dbFactory db.Factory
}

func NewListVipsHandler(dbFactory db.Factory) *ListVipsHandler {
	return &ListVipsHandler{
		dbFactory: dbFactory,
	}
}

func (h *ListVipsHandler) Handle(ctx context.Context, _ ListVipsQuery) (ListVipsResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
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

type InspectVipHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewInspectVipHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *InspectVipHandler {
	return &InspectVipHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *InspectVipHandler) Handle(ctx context.Context, query InspectVipQuery) (InspectVipResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return InspectVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	address, err := services.ResolveVip(ctx, h.identifierLookup, dbContext, query.Identifier)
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
