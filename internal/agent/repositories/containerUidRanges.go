package repositories

import (
	"beanstack/internal/agent/models"
	"context"
)

type ContainerUIDRangeRepository interface {
	FindFree(ctx context.Context) (*models.ContainerUIDRange, error)
	GetNextBlock(ctx context.Context) (uint32, error)
	Insert(uidRange *models.ContainerUIDRange)
	Update(uidRange *models.ContainerUIDRange)
}
