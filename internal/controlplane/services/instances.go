package services

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
)

func ResolveInstance(ctx context.Context, identifierLookup IdentifierLookup, dbContext db.Context, identifier string) (*models.Instance, error) {
	instanceID, err := identifierLookup.InstanceID(ctx, identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return nil, fmt.Errorf("instance not found: %w", err)
	}

	return instance, nil
}
