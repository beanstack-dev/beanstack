package services

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"

	"github.com/google/uuid"
)

func ResolveNode(ctx context.Context, dbContext db.Context, identifier string) (*models.Node, error) {
	nodeFilter := repositories.NewNodeFilter()

	nodeID, err := uuid.Parse(identifier)
	if err != nil {
		nodeFilter = nodeFilter.WithMachineID(identifier)
	} else {
		nodeFilter = nodeFilter.WithID(nodeID)
	}

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	return node, nil
}
