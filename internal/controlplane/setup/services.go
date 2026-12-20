package setup

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/services"
	"context"
	"fmt"
)

func IdentifierLookup(ctx context.Context, dbFactory db.Factory) (services.IdentifierLookup, error) {
	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context for identifier lookup: %w", err)
	}

	return services.NewIdentifierLookup(dbContext), nil
}
