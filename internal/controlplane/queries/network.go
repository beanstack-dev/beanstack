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
)

type ListNetworksQuery struct{}

type ListNetworksResult struct {
	Networks []*models.Network
}

func HandleListNetworks(ctx context.Context, _ ListNetworksQuery) (ListNetworksResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return ListNetworksResult{}, fmt.Errorf("creating db context: %w", err)
	}

	networks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter())
	if err != nil {
		return ListNetworksResult{}, fmt.Errorf("getting networks: %w", err)
	}

	return ListNetworksResult{Networks: networks}, nil
}

type InspectNetworkQuery struct {
	Identifier string
}

type InspectNetworkResult struct {
	Network *models.Network
}

func HandleInspectNetwork(ctx context.Context, query InspectNetworkQuery) (InspectNetworkResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return InspectNetworkResult{}, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.NetworkID(ctx, query.Identifier)
	if err != nil {
		return InspectNetworkResult{}, fmt.Errorf("getting network id: %w", err)
	}

	network, err := dbContext.Networks().Find(ctx, id)
	if err != nil {
		return InspectNetworkResult{}, fmt.Errorf("network not found: %w", err)
	}

	return InspectNetworkResult{Network: network}, nil
}
