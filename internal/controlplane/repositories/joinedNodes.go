package repositories

import (
	"beanstack/internal/controlplane/models"
	"context"
)

type JoinedNodeRepository interface {
	Upsert(joinedNode *models.JoinedNode)
	Delete(joinedNode *models.JoinedNode)
	List(ctx context.Context) ([]*models.JoinedNode, error)
}
